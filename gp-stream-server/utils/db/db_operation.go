package db

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/blang/semver"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pkg/errors"

	_ "github.com/greenplum-db/pq"
	"github.com/jmoiron/sqlx"
)

const (
	ExtensionNameRequired = "Extension name is required"
	tableNameRequired     = "TableName is required"
	schemaNameRequired    = "SchemaName is required"
	invalidColumnDesc     = "Invalid column description"
	// maxIdleConnNum maximum number of idle connections. This equals to the maxOpenConnNum, so the connection will be put back to the pool.
	maxIdleConnNum = 1
	// maxOpenConnNum maximum number of open connections, we only need one connection for each job.
	maxOpenConnNum = 1
	// timeout when trying to connect to gpdb. We use `select version()` to check whether the connection is ok
	GPDBConnectTimeout = 10
)

// GPDB version regexp message
const (
	GPDBVersionPattern = `Greenplum Database (\d+\.\d+\.\d+)`
)

var (
	// ErrGPDBisDoingRecover gpdb is doing recover.
	ErrGPDBisDoingRecover = errors.New("gpdb is doing recover")
	// ErrClockDiffLimitExceeded when gap between gpdb clock and gpss clock is greater than MaxClockDiff.
	ErrClockDiffLimitExceeded = errors.New("Clock difference between GPSS and GPDB exceeds 5 minute limit")
	gpdbVersionRegexp         = regexp.MustCompile(GPDBVersionPattern)
	MaxClockDiff              = time.Minute * 5
)

type GPDBConnectionImpl struct {
	dbConnection *sqlx.DB
	transaction  *sqlx.Tx
	gpdbVersion  *semver.Version
	ctx          context.Context
}

// OpenDBConnFromEnv opens a gpdb connection with env variables.
func OpenDBConnFromEnv(dbname string) (GPDBConnection, error) {
	krbsrvname, ok := os.LookupEnv("PGKRBSRVNAME")
	if !ok {
		krbsrvname = "postgres"
	}
	connstr := fmt.Sprintf("krbsrvname=%s dbname=%s", krbsrvname, dbname)
	conn, err := sqlx.Open("postgres", connstr)
	if err != nil {
		return nil, err
	}

	// By default, MaxLifeTime is 0. It means the connection won't be cleaned up.
	conn.SetMaxIdleConns(maxIdleConnNum)
	conn.SetMaxOpenConns(maxOpenConnNum)

	gpdbconn := &GPDBConnectionImpl{dbConnection: conn}
	err = gpdbconn.initDBConnection()
	if err != nil {
		conn.Close()
		return nil, err
	}

	return gpdbconn, nil
}

type libpqConnectionBuilder map[string]string

func NewLibpqConnectionBuilder() libpqConnectionBuilder {
	builder := make(libpqConnectionBuilder)
	krbsrvname, ok := os.LookupEnv("PGKRBSRVNAME")
	if !ok {
		krbsrvname = "postgres"
	}
	builder["krbsrvname"] = krbsrvname
	return builder
}

func (opt libpqConnectionBuilder) SetOption(key, value string) {
	opt[key] = value
}

func (opt libpqConnectionBuilder) setGeneralOptions(dbname, username, password, host string, port int) {
	opt["dbname"] = dbname
	opt["user"] = username
	if password != "" {
		opt["password"] = password
	}
	opt["host"] = host
	opt["port"] = strconv.Itoa(port)
}

func (opt libpqConnectionBuilder) DisableSSL() {
	opt["sslmode"] = "disable"
}

func (opt libpqConnectionBuilder) EnableFullSSL() {
	opt["sslmode"] = "verify-full"
}

func (opt libpqConnectionBuilder) Connection() (*sqlx.DB, error) {
	parts := make([]string, 0, len(opt))
	for k, v := range opt {
		parts = append(parts, fmt.Sprintf("%s=%s", k, v))
	}
	connstr := strings.Join(parts, " ")
	return sqlx.Open("postgres", connstr)
}

// OpenDBConn opens a normal db connection pool
func OpenDBConn(dbname, username, password, host string, port int) (GPDBConnection, error) {
	conn, err := OpenDBConnForDataAPI(dbname, username, password, host, port)
	if err != nil {
		return nil, err
	}
	conn.dbConnection.SetMaxIdleConns(maxIdleConnNum)
	conn.dbConnection.SetMaxOpenConns(maxOpenConnNum)
	return conn, nil
}

// OpenDBConnWithSSL opens a normal db connection pool
func OpenDBConnWithSSL(dbname, username, password, host string, port int) (GPDBConnection, error) {
	builder := NewLibpqConnectionBuilder()
	builder.setGeneralOptions(dbname, username, password, host, port)
	builder.EnableFullSSL()
	conn, err := builder.Connection()
	if err != nil {
		return nil, err
	}
	conn.SetMaxIdleConns(maxIdleConnNum)
	conn.SetMaxOpenConns(maxOpenConnNum)
	return &GPDBConnectionImpl{dbConnection: conn}, nil
}

// check db connection after open
func (conn *GPDBConnectionImpl) checkConnection(host string, port int, timeout int) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	ch := make(chan string)

	go func() {
		results := make([]string, 0)
		sql := "SELECT VERSION();"
		err := conn.Select(&results, sql)
		if err != nil {
			ch <- err.Error()
			return
		}
		ch <- "success"
	}()

	err_string := ""
	select {
	case res := <-ch:
		if res != "" && res == "success" {
			return nil
		} else {
			return errors.New(res)
		}
	case <-ctx.Done():
		err_string = fmt.Sprintf("failed to connect to gpdb: timeout, host:%s port:%d", host, port)
		return errors.New(err_string)
	}
}

// OpenDBConnForDataAPI is an temporary function for gpss Data API
func OpenDBConnForDataAPI(dbname, username, password, host string, port int) (*GPDBConnectionImpl, error) {
	builder := NewLibpqConnectionBuilder()
	// sslmode = require, that is only try an SSL connection.
	builder.setGeneralOptions(dbname, username, password, host, port)
	conn, err := builder.Connection()
	if err != nil {
		return nil, err
	}
	dbconn := &GPDBConnectionImpl{dbConnection: conn}
	// Connection() uses sqlx.Open(), which will not connet until the first connection is needed
	// we try to get a version here to check the connction.
	timeout := GPDBConnectTimeout
	timeout_str := os.Getenv("GPDB_CONNECT_TIMEOUT")
	if timeout_str != "" {
		timeout, err = strconv.Atoi(timeout_str)
		if err != nil {
			err_message := fmt.Sprintf("invalid timeout environment variable: %s, ", timeout_str)
			return nil, errors.New(err_message + err.Error())
		}
	}

	err = dbconn.checkConnection(host, port, timeout)
	// One situation to notice:
	// There is one case we should cover, that is gpdb enable ssl, but user sets "hostnossl" in pg_hba.conf.
	// In this case, gpss will try an SSL connection, if that fails, try a non-SSL connection.
	if err != nil && strings.Contains(err.Error(), "no pg_hba.conf entry") && strings.Contains(err.Error(), "SSL on") {
		gpss.Glogger.Warning("Try a non-SSL connection because of SSL connection failed: ", err.Error())
		builder.DisableSSL()
		conn, err = builder.Connection()
		if err != nil {
			return nil, err
		}
		dbconn.dbConnection = conn
		err = dbconn.checkConnection(host, port, timeout)

	}
	if err != nil {
		return nil, err
	}

	return dbconn, nil
}

// Disable ORCA, test for clock difference
func (conn *GPDBConnectionImpl) initDBConnection() error {
	localtime, _ := conn.GetDBTime()
	var result float64
	sql := fmt.Sprintf("SELECT EXTRACT(seconds from (now() - '%s')::interval)", localtime)
	r := conn.dbConnection.QueryRow(sql)
	err := r.Scan(&result)
	if err != nil {
		return err
	}
	diff := math.Abs(result * float64(time.Second))

	if time.Duration(diff) > MaxClockDiff {
		return ErrClockDiffLimitExceeded
	}

	return nil
}

// Close closes the connection
func (conn *GPDBConnectionImpl) Close() error {
	return conn.dbConnection.Close()
}

func (conn *GPDBConnectionImpl) Begin() error {
	if conn.transaction != nil {
		return errors.New("Cannot begin transaction; there is already a transaction in progress")
	}
	tx, err := conn.dbConnection.Beginx()
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			if e := tx.Rollback(); e != nil {
				gpss.Glogger.Errorf("Failed to rollback transaction %v", e)
			}
		}
	}()
	conn.transaction = tx
	return err
}

func (conn *GPDBConnectionImpl) Commit() error {
	if conn.transaction == nil {
		return errors.New("Cannot commit transaction; there is no transaction in progress")
	}
	err := conn.transaction.Commit()
	conn.transaction = nil
	return err
}

func (conn *GPDBConnectionImpl) Rollback() error {
	if conn.transaction == nil {
		return errors.New("Cannot rollback transaction; there is no transaction in progress")
	}
	err := conn.transaction.Rollback()
	conn.transaction = nil
	return err
}

// GetDBTime returns current timestamp string in postgres format
// Timestamp is not from DB but within current process.
// Originally clock_timestamp() is used to get from DB but in one
// customer's environment this may cause GPDB cluster to stuck.
// As a workaround get the timestamp using local clock.
// Always success.
func (conn *GPDBConnectionImpl) GetDBTime() (now string, err error) {
	n := time.Now().In(time.UTC)
	now = n.Format(gpss.DBTimeFormat)
	//err = conn.Get(&now, "SELECT clock_timestamp()::text")
	return now, nil
}

// CreateExtension runs sql to create extension if no exists
func (conn *GPDBConnectionImpl) CreateExtension(extension string) error {
	if len(extension) == 0 {
		return errors.New(ExtensionNameRequired)
	}
	sql := fmt.Sprintf("CREATE EXTENSION IF NOT EXISTS %s", extension)
	_, err := conn.Exec(sql)
	return err
}

// GetGpfmtVersion runs sql to query version of gpss formatter
func (conn *GPDBConnectionImpl) GetGpfmtVersion() (version string, err error) {
	err = conn.Get(&version, "SELECT gpfmt_version FROM gpfmt_version()")
	return
}

// GetDataflowVersion runs sql to query version of dataflow extension
func (conn *GPDBConnectionImpl) GetDataflowVersion() (version string, err error) {
	err = conn.Get(&version, "SELECT dataflow_version FROM dataflow_version()")
	return
}

func (conn *GPDBConnectionImpl) IsEmptyTable(schemaTable string) (bool, error) {
	if len(schemaTable) == 0 {
		return false, errors.New(tableNameRequired)
	}
	sql := fmt.Sprintf("SELECT EXISTS (SELECT * FROM %s LIMIT 1)", schemaTable)

	exist := make([]bool, 0)
	err := conn.Select(&exist, sql)
	if err != nil {
		return false, err
	}
	return !exist[0], nil
}

func (conn *GPDBConnectionImpl) CheckFunctionExist(schemaName, funcName string) (bool, error) {
	if len(schemaName) == 0 {
		return false, errors.New(schemaNameRequired)
	}
	if len(funcName) == 0 {
		return false, errors.New(tableNameRequired)
	}
	sql := `SELECT c.oid
	FROM pg_catalog.pg_proc c
	LEFT JOIN pg_catalog.pg_namespace n 
	ON n.oid = c.pronamespace
	WHERE c.proname = $1
	AND n.nspname = $2
	`
	oid := make([]int32, 0)
	err := conn.Select(&oid, sql, funcName, schemaName)
	if err != nil {
		return false, err
	}
	return len(oid) > 0, nil
}

func (conn *GPDBConnectionImpl) CheckTableExist(schemaName, tableName string) (bool, error) {
	if len(schemaName) == 0 {
		return false, errors.New(schemaNameRequired)
	}
	if len(tableName) == 0 {
		return false, errors.New(tableNameRequired)
	}

	sql := `SELECT c.oid
	FROM pg_catalog.pg_class c
	LEFT JOIN pg_catalog.pg_namespace n 
	ON n.oid = c.relnamespace
	WHERE c.relname = $1
	AND n.nspname = $2
	`

	oid := make([]int32, 0)
	err := conn.Select(&oid, sql, tableName, schemaName)
	if err != nil {
		return false, err
	}
	return len(oid) > 0, nil
}

func (conn *GPDBConnectionImpl) RenameTable(schema, oldTableName, newTableName string) error {
	oldTable := GetQuotedSchemaTable(schema, oldTableName)
	newTable := QuoteIdentifier(newTableName)
	sql := fmt.Sprintf("ALTER TABLE %s RENAME TO %s", oldTable, newTable)
	_, err := conn.Exec(sql)
	return err
}

func QuoteIdentifier(name string) string {
	end := strings.IndexRune(name, 0)
	if end > -1 {
		name = name[:end]
	}
	return `"` + strings.Replace(name, `"`, `""`, -1) + `"`
}

type ColumnAttribute struct {
	ColumnName string
	Type       string
	TypeMod    int32
	TypeOid    int32
	NotNull    bool
}

const headerSize = 4
const (
	OIDtext       = 25
	OIDbytea      = 17
	OIDvarchar    = 1043
	OIDbpchar     = 1042
	OIDvarbit     = 1562
	OIDbit        = 1560
	OIDnumeric    = 1700
	OIDnumericarr = 1231
)

func (fd ColumnAttribute) Name() string {
	return fd.ColumnName
}

func (fd ColumnAttribute) DatabaseTypeName() string {
	return strings.ToUpper(fd.Type)
}

func (fd ColumnAttribute) Length() (length int64, ok bool) {
	switch fd.TypeOid {
	case OIDtext, OIDbytea:
		return math.MaxInt64, true
	case OIDvarchar, OIDbpchar:
		if fd.TypeMod == -1 {
			return math.MaxInt64, true
		}
		return int64(fd.TypeMod - headerSize), true
	case OIDvarbit, OIDbit:
		if fd.TypeMod == -1 {
			return math.MaxInt64, true
		}
		return int64(fd.TypeMod), true
	default:
		return 0, false
	}
}

func (fd ColumnAttribute) DecimalSize() (precision, scale int64, ok bool) {
	switch fd.TypeOid {
	case OIDnumeric, OIDnumericarr:
		mod := fd.TypeMod - headerSize
		precision = int64((mod >> 16) & 0xffff)
		scale = int64(mod & 0xffff)
		return precision, scale, true
	default:
		return 0, 0, false
	}
}

func (fd ColumnAttribute) Nullable() (nullable, ok bool) {
	return !fd.NotNull, true
}

func (conn *GPDBConnectionImpl) DescribeTable(schemaName, tableName string) ([]ColumnType, error) {
	getAttributeSQL := `
	SELECT a.attname as ColumnName,
		   a.attnotnull as NotNull,
		   a.atttypmod as TypeMod,
		   t.typname as Type,
		   t.oid as TypeOid
	FROM pg_namespace n 
	LEFT JOIN pg_class c ON n.oid=c.relnamespace
	LEFT JOIN pg_attribute a ON c.oid = a.attrelid 
	LEFT JOIN pg_type t ON t.oid=a.atttypid 
	WHERE n.nspname=$1 
	AND c.relname=$2 
	AND a.attnum > 0
	AND a.attisdropped = 'f'
	ORDER BY a.attnum
	`

	columns := make([]ColumnAttribute, 0)
	err := conn.Select(&columns, getAttributeSQL, schemaName, tableName)
	if err != nil {
		return nil, err
	}

	types := make([]ColumnType, len(columns))
	for i, t := range columns {
		types[i] = t
	}
	return types, nil
}

type TableInfo struct {
	Name string
	Type string
}

func (conn *GPDBConnectionImpl) ListTable(schemaName string) ([]TableInfo, error) {
	if schemaName == "" {
		schemaName = "public"
	}

	sql := `
		SELECT c.relname as Name,
		CASE c.relkind
			WHEN 'r' THEN 'table'
			WHEN 'v' THEN 'view'
			WHEN 'i' THEN 'index'
			WHEN 'S' THEN 'sequence'
			WHEN 's' THEN 'special'
		END as Type
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r','')
			AND c.relstorage IN ('h', 'a', 'c', '')
			AND n.nspname = $1;
	`

	tables := []TableInfo{}
	err := conn.Select(&tables, sql, schemaName)
	return tables, err
}

type SchemaInfo struct {
	Name  string
	Owner string
}

func (conn *GPDBConnectionImpl) ListSchema() ([]SchemaInfo, error) {
	sql := `
		SELECT n.nspname AS "Name",
		pg_catalog.pg_get_userbyid(n.nspowner) AS "Owner"
		FROM pg_catalog.pg_namespace n
		WHERE n.nspname !~ '^pg_' AND n.nspname !~ '^gp_' AND n.nspname != 'information_schema'
		ORDER BY 1;
	`

	rows, err := conn.Query(sql)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	schemas := []SchemaInfo{}
	for rows.Next() {
		var schema SchemaInfo
		if err := rows.Scan(&schema.Name, &schema.Owner); err != nil {
			return nil, err
		}
		schemas = append(schemas, schema)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return schemas, nil
}

func GetQuotedSchemaTable(schema string, table string) string {
	return fmt.Sprintf("%s.%s", QuoteIdentifier(schema), QuoteIdentifier(table))
}

type ColumnDesc struct {
	ColName     string
	ColType     string
	Distributed bool
}

func (cd ColumnDesc) getNameWithType() string {
	return cd.ColName + " " + cd.ColType
}

// GenerateCreateTableSQL return create table sql by table name and column descriptions
func GenerateCreateTableSQL(tableName string, colDesc []ColumnDesc) (sql string) {
	if 0 == len(colDesc) {
		return
	}
	var columnSlice, distributedColumnSlice []string
	var columns, distributedColumns string
	columnSlice = make([]string, len(colDesc))
	for i, col := range colDesc {
		columnSlice[i] = col.getNameWithType()
		if col.Distributed {
			distributedColumnSlice = append(distributedColumnSlice, col.ColName)
		}
	}
	columns = strings.Join(columnSlice, ", ")
	distributedColumns = strings.Join(distributedColumnSlice, ", ")
	sql = fmt.Sprintf("CREATE TABLE %s (%s)", tableName, columns)
	if distributedColumns != "" {
		sql += fmt.Sprintf(" distributed by(%s)", distributedColumns)
	}
	return sql
}

func (conn *GPDBConnectionImpl) CreateTable(tableName string, colDesc []ColumnDesc) (sql.Result, error) {
	sql := GenerateCreateTableSQL(tableName, colDesc)
	if sql != "" {
		return conn.Exec(sql)
	}
	return nil, errors.New(invalidColumnDesc)
}
func (conn *GPDBConnectionImpl) Select(destination interface{}, query string, args ...interface{}) error {
	if conn.transaction != nil {
		return conn.transaction.Select(destination, query, args...)
	}
	return conn.dbConnection.Select(destination, query, args...)
}
func (conn *GPDBConnectionImpl) Get(destination interface{}, query string, args ...interface{}) error {
	if conn.transaction != nil {
		return conn.transaction.Get(destination, query, args...)
	}
	return conn.dbConnection.Get(destination, query, args...)
}

func (conn *GPDBConnectionImpl) Exec(query string, args ...interface{}) (sql.Result, error) {
	// uncomment this when debug
	// gpss.Glogger.Infof("exec: %s", query)
	if conn.ctx != nil {
		if conn.transaction != nil {
			return conn.transaction.ExecContext(conn.ctx, query, args...)
		}
		return conn.dbConnection.ExecContext(conn.ctx, query, args...)
	} else {
		if conn.transaction != nil {
			return conn.transaction.Exec(query, args...)
		}
		return conn.dbConnection.Exec(query, args...)
	}
}

func (conn *GPDBConnectionImpl) Query(query string, args ...interface{}) (*sql.Rows, error) {
	if conn.ctx != nil {
		if conn.transaction != nil {
			return conn.transaction.QueryContext(conn.ctx, query, args...)
		}
		return conn.dbConnection.QueryContext(conn.ctx, query, args...)
	} else {
		if conn.transaction != nil {
			return conn.transaction.Query(query, args...)
		}
		return conn.dbConnection.Query(query, args...)
	}
}

// IsDoingRecover checks if gpdb is doing recover
// if true, an error is return
func IsDoingRecover(dbcon GPDBConnection) (err error) {
	var ver *semver.Version
	ver, err = dbcon.GetGPDBVersion()
	if err != nil {
		return
	}
	if ver.Major < 6 {
		// we don't check gpdb5 currently
		return
	}
	if isDoingRecover(dbcon) {
		err = ErrGPDBisDoingRecover
	}
	return
}

func isDoingRecover(dbcon GPDBConnection) bool {
	// We didn't figure out if gpdb6 is doing recover currently.
	// There seems no sql query can represent the recover status.
	// after discussion, we return false here temporarily.
	return false
}

// GetGPDBVersion returns the semantic version of the given GPDB connection.
func (conn *GPDBConnectionImpl) GetGPDBVersion() (*semver.Version, error) {
	if conn.gpdbVersion != nil {
		return conn.gpdbVersion, nil
	}
	var err error
	results := make([]string, 0)
	sql := "SELECT VERSION();"
	err = conn.Select(&results, sql)
	if err != nil {
		return nil, err
	}
	ver, err := ParseGPDBVersion(results)
	if err != nil {
		return nil, err
	}
	// GPDBConnectionImpl is not designed to be thread safe for now.
	// Just cache the version without lock protection.
	conn.gpdbVersion = ver
	return conn.gpdbVersion, nil
}

func ParseGPDBVersion(results []string) (*semver.Version, error) {
	var err error
	errMsg := "'select version()' returns unexpected results: %v"
	if len(results) != 1 {
		err = errors.Errorf(errMsg, results)
		return nil, err
	}
	matches := gpdbVersionRegexp.FindStringSubmatch(results[0])
	if len(matches) != 2 {
		err = errors.Errorf(errMsg, results)
		return nil, err
	}
	ver, err := semver.Parse(matches[1])
	if err != nil {
		return nil, err
	}
	return &ver, nil
}

// HasPersistentErrorLogSupport returns true if the target gpdb supports
// external table persistent error log.
func (conn *GPDBConnectionImpl) HasPersistentErrorLogSupport() (bool, error) {
	ver, err := conn.GetGPDBVersion()
	if err != nil {
		return false, err
	}
	if ver.Major == 5 && ver.Minor >= 26 {
		return true, nil
	}
	if ver.Major == 6 && ver.Minor >= 6 {
		return true, nil
	}
	if ver.Major >= 7 {
		return true, nil
	}
	return false, nil
}

type ErrorLogType string

const (
	ErrorLogDisable    ErrorLogType = "f"
	ErrorLogEnable     ErrorLogType = "t"
	ErrorLogPersistent ErrorLogType = "p"
)

type ExtTableInfo struct {
	LogErrors ErrorLogType
}

// GetExtTableInfo queries the information of the given external table name. If the target table doesn't exist,
// nil will be returned.
func (conn *GPDBConnectionImpl) GetExtTableInfo(schemaName, tableName string) (info *ExtTableInfo, err error) {
	sql := ""
	gpdbVer, err := conn.GetGPDBVersion()
	if err != nil {
		return
	}
	if gpdbVer.Major > 6 {
		sql = `
SELECT logerrors
FROM
pg_catalog.pg_exttable t,
pg_catalog.pg_class c,
pg_catalog.pg_namespace n
WHERE c.relname = $1
AND n.oid = c.relnamespace
AND n.nspname = $2
AND t.reloid=c.oid`
		results := make([]ExtTableInfo, 0)
		err = conn.Select(&results, sql, tableName, schemaName)
		if err != nil {
			return
		}
		if len(results) == 0 {
			return
		}
		info = &results[0]
	} else if gpdbVer.Major == 6 {
		sql = `
SELECT logerrors, options
FROM
pg_catalog.pg_exttable t,
pg_catalog.pg_class c,
pg_catalog.pg_namespace n
WHERE c.relname = $1
AND n.oid = c.relnamespace
AND n.nspname = $2
AND t.reloid=c.oid`
		type result struct {
			LogErrors bool
			Options   *string
		}
		results := make([]result, 0)
		err = conn.Select(&results, sql, tableName, schemaName)
		if err != nil {
			return
		}
		if len(results) == 0 {
			return
		}
		info = &ExtTableInfo{}
		if !results[0].LogErrors {
			info.LogErrors = ErrorLogDisable
		} else if results[0].Options != nil && strings.Contains(*results[0].Options, "error_log_persistent=true") {
			info.LogErrors = ErrorLogPersistent
		} else {
			info.LogErrors = ErrorLogEnable
		}
	} else {
		sql = `
SELECT fmterrtbl, options
FROM
pg_catalog.pg_exttable t,
pg_catalog.pg_class c,
pg_catalog.pg_namespace n
WHERE c.relname = $1
AND n.oid = c.relnamespace
AND n.nspname = $2
AND t.reloid=c.oid`
		type result struct {
			FmtErrTbl *int64
			Options   *string
		}
		results := make([]result, 0)
		err = conn.Select(&results, sql, tableName, schemaName)
		if err != nil {
			return
		}
		if len(results) == 0 {
			return
		}
		info = &ExtTableInfo{}
		if results[0].FmtErrTbl == nil {
			info.LogErrors = ErrorLogDisable
		} else if results[0].Options != nil && strings.Contains(*results[0].Options, "error_log_persistent=true") {
			info.LogErrors = ErrorLogPersistent
		} else {
			info.LogErrors = ErrorLogEnable
		}
	}
	return
}
func (conn *GPDBConnectionImpl) SetContext(ctx context.Context) error {
	conn.ctx = ctx
	return nil
}
