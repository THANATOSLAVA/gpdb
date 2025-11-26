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

	"github.com/google/uuid"
	"github.com/pivotal/gp-stream-server/services"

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
	// GPDBConnectTimeout timeout when trying to connect to gpdb. We use `select version()` to check whether the connection is ok
	GPDBConnectTimeout = 10
)

// GPDBVersionPattern GPDB version regexp message
const (
	GPDBVersionPattern = `Greenplum Database (\d+\.\d+\.\d+)`
)

var _ GPDBConnection = (*GPDBConnectionImpl)(nil)

var (
	// ErrGPDBisDoingRecover gpdb is doing recover.
	ErrGPDBisDoingRecover = errors.New("gpdb is doing recover")
	// ErrClockDiffLimitExceeded when gap between gpdb clock and gpss clock is greater than MaxClockDiff.
	ErrClockDiffLimitExceeded = errors.New("Clock difference between GPSS and GPDB exceeds 5 minute limit")
	gpdbVersionRegexp         = regexp.MustCompile(GPDBVersionPattern)
	MaxClockDiff              = time.Minute * 5
	extensions                = []string{"gpss", "dataflow"}
)

var _ GPDBConnection = (*GPDBConnectionImpl)(nil)

type GPDBConnectionImpl struct {
	services.JobLogger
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

// OpenDBConn opens a normal db connection pool
func OpenDBConn(ctx context.Context, dsn *DataSourceName) (GPDBConnection, error) {
	conn, err := OpenDBConnForDataAPI(ctx, dsn)
	if err != nil {
		return nil, err
	}
	conn.dbConnection.SetMaxIdleConns(maxIdleConnNum)
	conn.dbConnection.SetMaxOpenConns(maxOpenConnNum)
	return conn, nil
}

// CheckConnection check db connection after open
func CheckConnection(conn GPDBConnection, host, port string, timeout int) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()

	ch := make(chan string, 1)
	go func() {
		results := make([]string, 0)
		sql := "SELECT VERSION();"
		if err := conn.Select(&results, sql); err != nil {
			ch <- err.Error()
		} else {
			ch <- "success"
		}
	}()

	select {
	case res := <-ch:
		if res != "" && res == "success" {
			return nil
		} else {
			conn.Close()
			return errors.New(res)
		}
	case <-ctx.Done():
		conn.Close()
		return errors.New(fmt.Sprintf("failed to connect to gpdb: timeout, host:%s port:%s", host, port))
	}
}

// OpenDBConnForDataAPI is a temporary function for gpss Data API
func OpenDBConnForDataAPI(ctx context.Context, dsn *DataSourceName) (*GPDBConnectionImpl, error) {
	conn, err := dsn.Open()
	if err != nil {
		return nil, err
	}
	dbconn := &GPDBConnectionImpl{dbConnection: conn}
	dbconn.SetLogger(services.ContextEffectiveLogger(ctx))
	// Connection() uses sqlx.Open(), which will not connect until the first connection is needed
	// we try to get a version here to check the connection.
	timeout, err := getConnectionTimeout()
	if err != nil {
		return nil, err
	}

	err = CheckConnection(dbconn, dsn.Host(), dsn.Port(), timeout)
	// One situation to notice:
	// There is one case we should cover, that is gpdb enable ssl, but user sets "hostnossl" in pg_hba.conf.
	// In this case, gpss will try an SSL connection, if that fails, try a non-SSL connection.
	if err != nil && strings.Contains(err.Error(), "no pg_hba.conf entry") && strings.Contains(err.Error(), "SSL on") {
		dbconn.Warning("Try a non-SSL connection because of SSL connection failed: ", err.Error())
		dsn.DisableSSL()
		conn, err = dsn.Open()
		if err != nil {
			return nil, err
		}
		dbconn.dbConnection = conn
		err = CheckConnection(dbconn, dsn.Host(), dsn.Port(), timeout)

	}
	if err != nil {
		return nil, err
	}

	return dbconn, nil
}

func getConnectionTimeout() (int, error) {
	env := os.Getenv("GPDB_CONNECT_TIMEOUT")
	if env == "" {
		return GPDBConnectTimeout, nil
	}
	if timeout, err := strconv.Atoi(env); err != nil {
		return 0, errors.New(fmt.Sprintf("invalid timeout environment variable: %s, ", env) + err.Error())
	} else {
		return timeout, nil
	}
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
				conn.Errorf("Failed to rollback transaction %v", e)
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

// CreateExtensions will create "gpss" and "dataflow" extension
func (conn *GPDBConnectionImpl) CreateExtensions() error {
	for _, extension := range extensions {
		if err := conn.CreateExtension(extension); err != nil {
			return err
		}
	}
	return nil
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

// CheckFunctionExist returns true if schemaName.funcName(argTypes) exists
// Because function allows overloading,we select by function names and then compare their argument types
func (conn *GPDBConnectionImpl) CheckFunctionExist(schemaName, funcName string, argTypes ...string) (bool, error) {
	if len(schemaName) == 0 {
		return false, errors.New(schemaNameRequired)
	}
	if len(funcName) == 0 {
		return false, errors.New(tableNameRequired)
	}

	// pg_get_function_arguments returns the argument list of a function
	sql := `SELECT pg_get_function_arguments(c.oid)
	FROM pg_catalog.pg_proc c
	LEFT JOIN pg_catalog.pg_namespace n 
	ON n.oid = c.pronamespace
	WHERE c.proname = $1
	AND n.nspname = $2
	`
	args := make([]string, 0)
	err := conn.Select(&args, sql, funcName, schemaName)
	// no functions found by schema and function name
	if err != nil || len(args) == 0 {
		return false, err
	}
	for _, raw := range args {
		// if any function matches with argTypes, then return true
		if CompareFunctionArgTypes(raw, argTypes) {
			return true, nil
		}
	}
	return false, nil
}

// CompareFunctionArgTypes returns true if parsed types from raw matches with expected types
// e.g.
//
//	raw: stu anyelement, properties json
//	expected: anyelement,json
func CompareFunctionArgTypes(raw string, expected []string) bool {
	// void, no args
	if strings.TrimSpace(raw) == "" {
		return len(expected) == 0
	}
	args := strings.Split(raw, ",")
	if len(args) != len(expected) {
		return false
	}
	for i, arg := range args {
		if expected[i] != strings.Split(strings.TrimSpace(arg), " ")[1] {
			return false
		}
	}
	return true
}

func (conn *GPDBConnectionImpl) CheckTableExist(schemaName, tableName string) (bool, error) {
	if len(schemaName) == 0 {
		return false, errors.New(schemaNameRequired)
	}
	if len(tableName) == 0 {
		return false, errors.New(tableNameRequired)
	}

	sql := `SELECT EXISTS (
		SELECT c.oid
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n
		ON n.oid = c.relnamespace
		WHERE c.relname = $1
		AND n.nspname = $2
	)
	`
	exist := make([]bool, 0)
	err := conn.Select(&exist, sql, tableName, schemaName)
	if err != nil {
		return false, err
	}
	return exist[0], nil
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
		t.ColumnName = strings.ToLower(t.ColumnName)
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

	sql := ""
	gpdbVer, err := conn.GetGPDBVersion()
	if err != nil {
		return nil, err
	}
	if gpdbVer.Major >= 7 {
		sql = `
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
			AND c.relam IN (2, 3434, 3435, null)
			AND n.nspname = $1;
	`

	} else {
		sql = `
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
	}

	tables := []TableInfo{}
	err = conn.Select(&tables, sql, schemaName)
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
	if len(colDesc) == 0 {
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

func (conn *GPDBConnectionImpl) ExecSQLQuery(query SQLQuery) (sql.Result, error) {
	return conn.Exec(query.Construct())
}

func (conn *GPDBConnectionImpl) ExplainSQLQuery(query SQLQuery) (sql.Result, error) {
	q := "EXPLAIN " + query.Construct()
	conn.Debugln("SQL syntax check:", q)
	return conn.Exec(q)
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
	if isDoingRecover() {
		err = ErrGPDBisDoingRecover
	}
	return
}

func isDoingRecover() bool {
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
SELECT logerrors, ftoptions
FROM
pg_catalog.pg_exttable t,
pg_catalog.pg_class c,
pg_catalog.pg_namespace n,
pg_catalog.pg_foreign_table f
WHERE c.relname = $1
AND n.oid = c.relnamespace
AND n.nspname = $2
AND t.reloid = c.oid
AND f.ftrelid = t.reloid`
		type result struct {
			LogErrors bool
			Ftoptions *string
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
		} else if results[0].Ftoptions != nil && strings.Contains(*results[0].Ftoptions, "log_errors=p") {
			info.LogErrors = ErrorLogPersistent
		} else {
			info.LogErrors = ErrorLogEnable
		}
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

type StorageType string

const (
	StorageHeap        StorageType = "heap"
	StorageAO          StorageType = "ao"
	StorageAOCO        StorageType = "aoco"
	StorageForeign     StorageType = "foreign"
	StoragePartitioned StorageType = "partitioned"
)

func (conn *GPDBConnectionImpl) GetTableStorage(schemaName, tableName string) (storageType StorageType, err error) {
	v, err := conn.GetGPDBVersion()
	if err != nil {
		return "", err
	}
	if v.Major < 6 {
		return "", errors.Errorf("GPDB 5X doesn't support GetTableStorage() in gpss")
	}
	b, err := conn.CheckTableExist(schemaName, tableName)
	if err != nil {
		return "", err
	}
	if !b {
		return "", errors.New(fmt.Sprintf("GetTableStorage: There is no the table %s in gpdb", tableName))
	}
	if v.Major >= 7 {
		sql := `
SELECT 
CASE c.relkind 
WHEN 'r' THEN 'table'
WHEN 'v' THEN 'view' 
WHEN 'm' THEN 'materialized view' 
WHEN 'i' THEN 'index'
WHEN 'S' THEN 'sequence' 
WHEN 's' THEN 'special' 
WHEN 'f' THEN 'foreign table'
WHEN 'p' THEN 'partitioned table' 
WHEN 'I' THEN 'partitioned index' END,
a.amname 
FROM pg_catalog.pg_class c
LEFT JOIN pg_catalog.pg_namespace n 
ON n.oid = c.relnamespace
LEFT JOIN pg_catalog.pg_am a 
ON a.oid = c.relam
WHERE c.relkind IN ('r','p','v','m','S','f','') 
AND c.relname = $1 
AND n.nspname = $2;
`
		type result struct {
			Case   *string
			Amname *string
		}
		results := make([]result, 0)
		err = conn.Select(&results, sql, tableName, schemaName)
		if err != nil {
			return "", err
		}
		if len(results) == 0 || len(results) >= 2 {
			return "", errors.New("checking table type error, the length of return value is zero or more than one")
		}
		switch *results[0].Case {
		case "partitioned table":
			return StoragePartitioned, nil
		case "foreign table":
			return StorageForeign, nil
		case "table":
			{
				switch *results[0].Amname {
				case "heap":
					return StorageHeap, nil
				case "ao_row":
					return StorageAO, nil
				case "ao_column":
					return StorageAOCO, nil
				default:
					return "", errors.New("checking heap table storage error, we can not recognize the storage type of the table")
				}
			}
		default:
			return "", errors.New("can not recognize the storage type of the table")
		}
	} else if v.Major == 6 {
		sql := `
SELECT EXISTS 
(SELECT 
FROM pg_partition,
pg_catalog.pg_namespace n
WHERE parrelid = $1::regclass
AND n.nspname = $2)`
		resultsPartition := make([]bool, 0)
		err = conn.Select(&resultsPartition, sql, tableName, schemaName)
		if err != nil {
			return "", err
		}
		if len(resultsPartition) == 0 || len(resultsPartition) >= 2 {
			return "", errors.New("checking patitioned table type error, the length of return value is zero or more than one")
		}
		if resultsPartition[0] {
			return StoragePartitioned, nil
		}
		sql = `
SELECT relstorage
FROM
pg_catalog.pg_class c,
pg_catalog.pg_namespace n
WHERE c.relname = $1
AND n.oid = c.relnamespace
AND n.nspname = $2`
		results := make([]StorageType, 0)
		err = conn.Select(&results, sql, tableName, schemaName)
		if err != nil {
			return "", err
		}
		if len(results) == 0 || len(results) >= 2 {
			return "", errors.New("checking table type error, the length of return value is zero or more than one")
		}
		switch results[0] {
		case "h":
			return StorageHeap, nil
		case "a":
			return StorageAO, nil
		case "c":
			return StorageAOCO, nil
		case "x":
			return StorageForeign, nil
		default:
			return "", errors.New("the storage type of the table is not heap, ao, aoco or foreign")
		}
	}
	return "", errors.New("can not recognize the storage type of the table")
}

func (conn *GPDBConnectionImpl) checkPrimaryOrUniqueKey(schemaName, tableName, colName string, keyType string) (res bool, err error) {
	b, err := conn.CheckTableExist(schemaName, tableName)
	if err != nil {
		return false, err
	}
	if !b {
		return false, errors.New(fmt.Sprintf("CheckPrimaryOrUniqueKey: There is no the table %s in gpdb", tableName))
	}
	sql := `
SELECT EXISTS (
SELECT
    pg_constraint.conname AS k_name,
    pg_attribute.attname AS colname
FROM
pg_catalog.pg_namespace n,
    pg_constraint
INNER JOIN pg_class ON pg_constraint.conrelid = pg_class.oid
INNER JOIN pg_attribute ON pg_attribute.attrelid = pg_class.oid
AND pg_attribute.attnum = ANY(pg_constraint.conkey)
AND array_length(pg_constraint.conkey, 1) = 1                                     
INNER JOIN pg_type ON pg_type.oid = pg_attribute.atttypid
WHERE
    pg_class.relname = $1
AND pg_attribute.attname = $2
AND n.nspname = $3
AND pg_constraint.contype = $4);
	`
	result := make([]bool, 0)
	err = conn.Select(&result, sql, tableName, colName, schemaName, keyType)
	if err != nil {
		return false, err
	}
	if len(result) == 1 {
		return result[0], nil
	} else {
		return false, errors.New(fmt.Sprintf("Error happen when checking whether there is primary or unique key of %s 's %s", tableName, colName))
	}
}

func (conn *GPDBConnectionImpl) CheckUniqueKey(schemaName, tableName, uniqueColName string) (res bool, err error) {
	return conn.checkPrimaryOrUniqueKey(schemaName, tableName, uniqueColName, "u")
}

func (conn *GPDBConnectionImpl) CheckPrimaryKey(schemaName, tableName, primaryColName string) (res bool, err error) {
	return conn.checkPrimaryOrUniqueKey(schemaName, tableName, primaryColName, "p")
}

func (conn *GPDBConnectionImpl) checkCombinePrimaryOrUniqueKeys(schemaName, tableName string, keyNames []string, keyType string) (res bool, err error) {
	v, err := conn.GetGPDBVersion()
	if err != nil {
		return false, err
	}
	if v.Major < 6 {
		return false, errors.Errorf("GPDB 5X doesn't support checkCombinePrimaryOrUniqueKeys() in gpss")
	}

	b, err := conn.CheckTableExist(schemaName, tableName)
	if err != nil {
		return false, err
	}
	if !b {
		return false, errors.New(fmt.Sprintf("CheckCombinePrimaryOrUniqueKeys: There is no the table %s in gpdb", tableName))
	}
	sql := `
	SELECT EXISTS (
		SELECT
			pg_constraint.conname AS k_name,
			pg_attribute.attname AS colname
		FROM
		pg_catalog.pg_namespace n,
			pg_constraint
		INNER JOIN pg_class ON pg_constraint.conrelid = pg_class.oid
		INNER JOIN pg_attribute ON pg_attribute.attrelid = pg_class.oid
		INNER JOIN pg_type ON pg_type.oid = pg_attribute.atttypid
		WHERE
			pg_class.relname = $1
		AND n.nspname = $3
		AND pg_constraint.contype = $4
		AND pg_constraint.conkey = (select array_agg(attnum) from
		(with colinfo as (select unnest($2::text[]) as attname)
		select attnum
		from
		pg_catalog.pg_namespace n,
		pg_attribute att, colinfo
		where
		n.nspname = $3 AND
		attrelid= $1::regclass AND
		att.attname = colinfo.attname) as res)
		);
	`
	result := make([]bool, 0)
	colNames := "{" + strings.Join(keyNames, ", ") + "}"
	err = conn.Select(&result, sql, tableName, colNames, schemaName, keyType)
	if err != nil {
		return false, err
	}
	if len(result) == 1 {
		return result[0], nil
	} else {
		return false, errors.New(fmt.Sprintf("Error happen when checking whether there is combined primary or unique key of %s 's %s", tableName, keyNames))
	}
}

func (conn *GPDBConnectionImpl) CheckCombineUniqueKeys(schemaName, tableName string, uniqueColNames []string) (res bool, err error) {
	return conn.checkCombinePrimaryOrUniqueKeys(schemaName, tableName, uniqueColNames, "u")
}

func (conn *GPDBConnectionImpl) CheckCombinePrimaryKeys(schemaName, tableName string, primaryColNames []string) (res bool, err error) {
	return conn.checkCombinePrimaryOrUniqueKeys(schemaName, tableName, primaryColNames, "p")
}

func (conn *GPDBConnectionImpl) CurrentTempSchema() (string, error) {
	type result struct {
		Schema *string
	}
	results := make([]result, 0)
	sql := "select nspname as schema from pg_namespace where oid  =  pg_my_temp_schema()"
	err := conn.Select(&results, sql)
	if err != nil {
		return "", err
	}
	if len(results) == 0 {
		return "", errors.New("no temp schema found for current session")
	}
	return *(results[0].Schema), nil
}

// ReadFile will read a text file from absolute filePath on gpdb segment,
// if there are multi segments, ReadFile will assume there is a copy of filePath on every segment,
// so ReadFile will only pick a random segment and read the file from that segment,
// the connection user should have read permission to filePath
func (conn *GPDBConnectionImpl) ReadFile(filePath string) (string, error) {
	var (
		createTable = "create external web temp table %s (line text) execute 'cat %s' ON segment 1 format 'text' (DELIMITER 'OFF')"
		table       = fmt.Sprintf("tbl_%s", strings.ReplaceAll(uuid.New().String(), "-", ""))
		err         error
	)
	if _, err = conn.Exec(fmt.Sprintf(createTable, table, filePath)); err != nil {
		return "", err
	}
	defer func() {
		_, _ = conn.Exec(fmt.Sprintf("drop external table %s", table))
	}()

	var results = make([]string, 0)
	if err = conn.Select(&results, fmt.Sprintf("select line from %s", table)); err != nil {
		return "", err
	}
	return strings.Join(results, "\n"), nil
}

func FormatColumnsToString(columns []ColumnType, withType bool) string {
	if len(columns) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(strings.ToLower(columns[0].Name()))
	if withType {
		sb.WriteString(" ")
		sb.WriteString(strings.ToLower(columns[0].DatabaseTypeName()))
	}
	for i := 1; i < len(columns); i++ {
		sb.WriteString(",")
		sb.WriteString(strings.ToLower(columns[i].Name()))
		if withType {
			sb.WriteString(" ")
			sb.WriteString(strings.ToLower(columns[i].DatabaseTypeName()))
		}
	}
	return sb.String()
}
