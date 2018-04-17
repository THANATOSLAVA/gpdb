package controller

import (
	"bytes"
	"crypto/md5"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	protobuf "github.com/golang/protobuf/ptypes/empty"
	"github.com/greenplum-db/gpss/api"
	"github.com/pf-qiu/pq"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/reflection"
)

var GpssPrefix = "gpss"
var GpfdistAddress = ""
var GpfdistEncrypted = false

type server struct{}

type encryption struct {
	CertFile string
	KeyFile  string
	CAFile   string
}

type ListenConfig struct {
	Host       string
	Port       int32
	Encryption encryption
}

type GpfdistConfig struct {
	Host       string
	Port       int32
	Encryption encryption
}

type Config struct {
	ListenAddress ListenConfig
	Gpfdist       GpfdistConfig
}

type Operation int

// operation enum
const (
	Insert = iota
	Update = iota
	Merge  = iota
)

// S is a grpc server structure.
var S = &server{}

func (c *Config) Validate() bool {
	return true
}

func grpcInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	writereq, ok := req.(*api.WriteRequest)

	p, _ := peer.FromContext(ctx)
	if ok {
		log.Println("Before: ", p.Addr, info.FullMethod, writereq.Session, len(writereq.Rows))
	} else {
		log.Println("Before: ", p.Addr, info.FullMethod, req)
	}
	resp, err = handler(ctx, req)
	log.Println("After: ", p.Addr, info.FullMethod, resp, err)
	return resp, err
}

// Run
func Run(conf *Config) {
	grpcaddr := fmt.Sprintf("%s:%d", conf.ListenAddress.Host, conf.ListenAddress.Port)
	/* create socket */
	lis, err := net.Listen("tcp", grpcaddr)
	if err != nil {
		log.Fatalf("Failed to Listen port %v : %v", grpcaddr, err.Error())
	}

	var ser *grpc.Server
	if conf.ListenAddress.Encryption.CertFile != "" {
		certificate, err := tls.LoadX509KeyPair(conf.ListenAddress.Encryption.CertFile, conf.ListenAddress.Encryption.KeyFile)
		if err != nil {
			log.Fatalf("could not load TLS keys: %v", err.Error())
		}
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(conf.ListenAddress.Encryption.CAFile)
		if err != nil {
			log.Fatalf("could not read ca file: %v", err.Error())
		}
		if ok := certPool.AppendCertsFromPEM(ca); !ok {
			log.Fatalf("could not append ca")
		}
		creds := credentials.NewTLS(&tls.Config{
			ClientAuth:   tls.NoClientCert,
			Certificates: []tls.Certificate{certificate},
			ClientCAs:    certPool,
		})
		ser = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor), grpc.Creds(creds))
	} else {
		/* init grpc server */
		ser = grpc.NewServer(grpc.UnaryInterceptor(grpcInterceptor))
	}
	api.RegisterGpssServer(ser, S)

	reflection.Register(ser)

	/* sanity check */
	if err := ser.Serve(lis); err != nil {
		log.Fatalf("Failed to serve: %v", err)
	}
}

func buildConnString(in *api.ConnectRequest) string {
	var opts bytes.Buffer

	if len(in.GetHost()) > 0 {
		opts.WriteString(fmt.Sprintf("host=%s ", in.GetHost()))
	}

	if in.GetPort() > 0 {
		opts.WriteString(fmt.Sprintf("port=%v ", in.GetPort()))
	}

	if len(in.GetUsername()) > 0 {
		opts.WriteString(fmt.Sprintf("user=%s ", in.GetUsername()))
	}

	if len(in.GetPassword()) > 0 {
		opts.WriteString(fmt.Sprintf("password=%s ", in.GetPassword()))
	}

	if len(in.GetDB()) > 0 {
		opts.WriteString(fmt.Sprintf("dbname=%s ", in.GetDB()))
	} else {
		log.Println("Notice: no database provided, use username as database")
	}

	if in.GetUseSSL() {
		opts.WriteString(fmt.Sprintf("sslmode=verify-full"))
	} else {
		opts.WriteString(fmt.Sprintf("sslmode=disable"))
	}

	return opts.String()
}

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *server) Connect(ctx context.Context, request *api.ConnectRequest) (*api.Session, error) {
	opt := buildConnString(request)
	sessid, err := GetSessionManager().NewSession(opt)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &api.Session{ID: sessid}, nil
}

// Close frees all resources allocated for a session.
func (s *server) Disconnect(ctx context.Context, session *api.Session) (*protobuf.Empty, error) {
	err := GetSessionManager().DelSession(session.ID)
	if err != nil {
		err = status.Error(codes.Internal, err.Error())
	}
	return &protobuf.Empty{}, err
}

func getSessionByID(requestSession *api.Session) (*Session, error) {
	if requestSession == nil {
		return nil, status.Error(codes.InvalidArgument, "Empty session")
	}

	session, ok := GetSessionManager().GetSession(requestSession.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists,sessionID:%s", requestSession.ID))
	}

	return session, nil
}

func execInsert(table, extTable string, columns []string, session *Session) {
	defer session.QueryGroup.Done()

	session.operationStartTime = int32(time.Now().Unix())
	columnList := strings.Join(columns, ",")
	query := fmt.Sprintf("INSERT INTO %s(%s) SELECT %s FROM %s;",
		table, columnList, columnList, extTable)

	result, err := session.DB.Exec(query)
	log.Println("Insert query:", query)
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		session.affectedRows = affectedRows
	}
	log.Println("execInsert: ", err)
	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.StatusChannel <- err
	session.queryDone = true
}

// table, extTable have been quoted
func generateUpdateSQL(table, extTable string, match []string, update []string, condition string) string {
	updateSub := make([]string, len(update))
	for i, s := range update {
		updateSub[i] = fmt.Sprintf("%s = ext.%s", pq.QuoteIdentifier(s), pq.QuoteIdentifier(s))
	}
	updateClause := strings.Join(updateSub, ",")

	matchSub := make([]string, len(match))
	for i, s := range match {
		matchSub[i] = fmt.Sprintf("into_table.%s = ext.%s", pq.QuoteIdentifier(s), pq.QuoteIdentifier(s))
	}
	matchClause := strings.Join(matchSub, " AND ")

	query := fmt.Sprintf("UPDATE %s AS into_table SET %s FROM %s ext WHERE %s", table, updateClause, extTable, matchClause)
	cond := strings.TrimSpace(condition)
	if len(cond) > 0 {
		query += fmt.Sprintf(" AND (%s)", cond)
	}

	return query
}

func execUpdate(table, extTable string, match []string, update []string, condition string, session *Session) {
	defer session.QueryGroup.Done()

	query := generateUpdateSQL(table, extTable, match, update, condition)

	session.operationStartTime = int32(time.Now().Unix())

	result, err := session.DB.Exec(query)
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		session.affectedRows = affectedRows
	}
	log.Println("execUpdate query:", query)
	log.Println("execUpdate err:", err)
	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.StatusChannel <- err
	session.queryDone = true
}

func getExtTableName(request *api.OpenRequest) string {
	hasher := md5.New()
	hasher.Write([]byte(GpfdistAddress))
	hasher.Write([]byte(request.SchemaName))
	hasher.Write([]byte(request.TableName))
	errorLimitCount, errorLimitPercentage := getErrorLimit(request)
	if errorLimitCount != 0 {
		var buf = make([]byte, 8)
		binary.BigEndian.PutUint64(buf, uint64(errorLimitCount))
		hasher.Write(buf)
	} else if errorLimitPercentage != 0 {
		var buf = make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(errorLimitPercentage))
		hasher.Write(buf)
	}

	result := hasher.Sum(nil)
	return "gpssext_" + hex.EncodeToString(result)
}

func getTmpTableName(request *api.OpenRequest) string {
	hasher := md5.New()
	hasher.Write([]byte(GpfdistAddress))
	hasher.Write([]byte(request.SchemaName))
	hasher.Write([]byte(request.TableName))
	result := hasher.Sum(nil)
	return "gpsstmp_" + hex.EncodeToString(result)
}

func getErrorLimit(request *api.OpenRequest) (int64, int32) {
	errorLimitCount := int64(0)
	errorLimitPercentage := int32(0)
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		errorLimitCount = option.InsertOption.ErrorLimitCount
		errorLimitPercentage = option.InsertOption.ErrorLimitPercentage
	case *api.OpenRequest_UpdateOption:
		errorLimitCount = option.UpdateOption.ErrorLimitCount
		errorLimitPercentage = option.UpdateOption.ErrorLimitPercentage
	case *api.OpenRequest_MergeOption:
		errorLimitCount = option.MergeOption.ErrorLimitCount
		errorLimitPercentage = option.MergeOption.ErrorLimitPercentage
	}
	return errorLimitCount, errorLimitPercentage
}

func checkExtTableColumns(request *api.OpenRequest, db *sql.DB) error {
	dstSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(request.SchemaName), pq.QuoteIdentifier(request.TableName))
	types, err := describeTable(dstSchemaTableName, db)
	if err != nil {
		return err
	}
	var columns []string
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		columns = option.InsertOption.InsertColumns
	case *api.OpenRequest_UpdateOption:
		columns = append(option.UpdateOption.MatchColumns, option.UpdateOption.UpdateColumns...)
	case *api.OpenRequest_MergeOption:
		columns = append(append(option.MergeOption.InsertColumns, option.MergeOption.MatchColumns...), option.MergeOption.UpdateColumns...)
	}
	for _, c := range columns {
		found := false
		for _, t := range types {
			if t.Name() == c {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("Missing column %s", c)
		}
	}

	return nil
}

func checkOpenParameters(request *api.OpenRequest) error {
	if request.Option == nil {
		return fmt.Errorf("Option not provided")
	}

	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		if len(option.InsertOption.InsertColumns) == 0 {
			return fmt.Errorf("InsertColumns not provided")
		}
	case *api.OpenRequest_UpdateOption:
		if len(option.UpdateOption.MatchColumns) == 0 {
			return fmt.Errorf("MatchColumns not provided")
		}
		if len(option.UpdateOption.UpdateColumns) == 0 {
			return fmt.Errorf("UpdateColumns not provided")
		}
	case *api.OpenRequest_MergeOption:
		if len(option.MergeOption.InsertColumns) == 0 {
			return fmt.Errorf("merge InsertColumns not provided")
		}
		if len(option.MergeOption.MatchColumns) == 0 {
			return fmt.Errorf("merge MatchColumns not provided")
		}
		if len(option.MergeOption.UpdateColumns) == 0 {
			return fmt.Errorf("merge UpdateColumns not provided")
		}
	default:
		return fmt.Errorf("Unknown operation")
	}
	return nil
}

func createExtTable(request *api.OpenRequest, db *sql.DB) (string, error) {
	var err error

	extTableNameRaw := getExtTableName(request)

	var extSchemaRaw string
	if request.StagingSchema != "" {
		extSchemaRaw = request.StagingSchema
	} else {
		extSchemaRaw = request.SchemaName
	}
	extSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(extSchemaRaw), pq.QuoteIdentifier(extTableNameRaw))
	dstSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(request.SchemaName), pq.QuoteIdentifier(request.TableName))

	ok, err := checkTableExist(extSchemaRaw, extTableNameRaw, db)
	if err != nil {
		return "", err
	}

	if !ok {
		errLimit := ""
		errorLimitCount, errorLimitPercentage := getErrorLimit(request)
		if errorLimitCount != 0 {
			errLimit = fmt.Sprintf("LOG ERRORS SEGMENT REJECT LIMIT %v ROWS", errorLimitCount)
		} else if errorLimitPercentage != 0 {
			errLimit = fmt.Sprintf("LOG ERRORS SEGMENT REJECT LIMIT %v PERCENT", errorLimitPercentage)
		}

		gpfdistPrefix := "gpfdist"
		if GpfdistEncrypted {
			gpfdistPrefix = "gpfdists"
		}
		extTableQuery := fmt.Sprintf(`CREATE EXTERNAL TABLE %s(LIKE %s)
			LOCATION('%s://%s/%s/%s')
			FORMAT 'CUSTOM' (formatter = 'protobuf_in') %s;`,
			extSchemaTableName, dstSchemaTableName, gpfdistPrefix, GpfdistAddress, GpssPrefix,
			url.QueryEscape(extSchemaTableName), errLimit)
		log.Println(extTableQuery)
		_, err = db.Exec(extTableQuery)
		if err != nil {
			return "", err
		}
	}
	return extSchemaTableName, nil
}

func createTmpTable(request *api.OpenRequest, db *sql.DB) (string, error) {
	var err error

	tmpTableNameRaw := getTmpTableName(request)

	var tmpSchemaRaw string
	if request.StagingSchema != "" {
		tmpSchemaRaw = request.StagingSchema
	} else {
		tmpSchemaRaw = request.SchemaName
	}
	tmpSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(tmpSchemaRaw), pq.QuoteIdentifier(tmpTableNameRaw))
	dstSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(request.SchemaName), pq.QuoteIdentifier(request.TableName))

	ok, err := checkTableExist(tmpSchemaRaw, tmpTableNameRaw, db)
	if err != nil {
		return "", err
	}

	if !ok {
		tmpTableQuery := fmt.Sprintf(`CREATE TABLE %s(LIKE %s)`, tmpSchemaTableName, dstSchemaTableName)
		log.Println(tmpTableQuery)
		_, err = db.Exec(tmpTableQuery)
		if err != nil {
			return "", err
		}
	}
	return tmpSchemaTableName, nil
}

func execMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, session *Session) {
	defer session.QueryGroup.Done()

	session.operationStartTime = int32(time.Now().Unix())
	columnList := strings.Join(insert, ",")
	query := fmt.Sprintf("INSERT INTO %s(%s) SELECT %s FROM %s;",
		tmpTable, columnList, columnList, extTable)

	tx, err := session.DB.Begin()
	commit := false
	result, err := tx.Exec(query)
	log.Printf("Insert query: %s, result %v\n", query, result)
	log.Println("execInsert: ", err)
	var updateAffecteRows, insertAffecteRows int64
	//update
	updateAffecteRows, err = updateDstFromTmp(dstTable, tmpTable, match, update, condition, tx)
	if err == nil {
		//insert
		insertAffecteRows, err = insertDstFromTmp(dstTable, tmpTable, match, insert, tx)
		if err == nil {
			session.affectedRows = updateAffecteRows + insertAffecteRows
			err = truncateTmpTable(tmpTable, tx)
			if err == nil {
				commit = true
			} else {
				log.Println("truncate temp table error: ", err)
			}
		} else {
			log.Println("insert dest from temp table err: ", err)
		}
	} else {
		log.Println("update dest from temp table err: ", err)
	}

	if commit {
		tx.Commit()
	} else {
		tx.Rollback()
	}

	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.err = err
	session.StatusChannel <- err
	session.queryDone = true

}

// Prepare prepares Session for read or write operation.
func (s *server) Open(ctx context.Context, request *api.OpenRequest) (*protobuf.Empty, error) {
	err := checkOpenParameters(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	// Ensure there's only one query is running for each session
	if !session.Prepare() {
		return nil, status.Error(codes.Internal, "Session is already opened")
	}

	dstSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(request.SchemaName), pq.QuoteIdentifier(request.TableName))
	ok, err := checkTableExist(request.SchemaName, request.TableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+dstSchemaTableName)
	}

	err = checkExtTableColumns(request, session.DB)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	extSchemaTableName, err := createExtTable(request, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	session.extTableName = extSchemaTableName

	GetSessionManager().RegisterChannel(extSchemaTableName, session.DataChannel)
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		session.operation = Insert
		asyncExecInsert(dstSchemaTableName, extSchemaTableName, option.InsertOption.InsertColumns, session)
	case *api.OpenRequest_UpdateOption:
		session.operation = Update
		asyncExecUpdate(dstSchemaTableName,
			extSchemaTableName,
			option.UpdateOption.MatchColumns,
			option.UpdateOption.UpdateColumns,
			option.UpdateOption.Condition,
			session)
	case *api.OpenRequest_MergeOption:
		session.operation = Merge
		tmpSchemaTableName, err := createTmpTable(request, session.DB)
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}

		asyncExecMerge(dstSchemaTableName, tmpSchemaTableName, extSchemaTableName,
			option.MergeOption.MatchColumns, option.MergeOption.UpdateColumns,
			option.MergeOption.InsertColumns, option.MergeOption.Condition,
			session)
	}

	return &protobuf.Empty{}, nil
}
func asyncExecInsert(table, extTable string, columns []string, session *Session) {
	session.QueryGroup.Add(1)
	go execInsert(table, extTable, columns, session)
}

func asyncExecUpdate(table, extTable string, match []string, update []string, condition string, session *Session) {
	session.QueryGroup.Add(1)
	go execUpdate(table, extTable, match, update, condition, session)
}

func asyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, session *Session) {
	session.QueryGroup.Add(1)
	go execMerge(dstTable, tmpTable, extTable, match, update, insert, condition, session)
}

func (s *server) Write(ctx context.Context, request *api.WriteRequest) (*protobuf.Empty, error) {
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}
	if request.Rows == nil {
		e := status.Error(codes.InvalidArgument, fmt.Sprintf("Request Rows Empty"))
		return nil, e
	}

	// Start a goroutine to write data to dataChannel
	session.DataGroup.Add(1)
	go func(session *Session, rows []*api.RowData) {
		data := make([][]byte, len(rows))

		for i, row := range rows {
			data[i] = row.Data
		}
	DataSent:
		for !session.queryDone {
			select {
			case session.DataChannel <- data:
				atomic.AddInt64(&session.dataCount, int64(len(rows)))
				break DataSent
			case <-time.After(time.Second):
			}
		}
		session.StatusChannel <- nil
		session.DataGroup.Done()
	}(session, request.Rows)

	err = <-session.StatusChannel
	if err != nil {
		session.err = err
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &protobuf.Empty{}, nil
}

func updateDstFromTmp(dstTable, tmpTable string, matchColumns []string, updateColumns []string, condition string, tx *sql.Tx) (int64, error) {
	affectedRows := int64(0)
	query := generateUpdateSQL(dstTable,
		tmpTable,
		matchColumns,
		updateColumns,
		condition)
	result, err := tx.Exec(query)
	log.Println("update dst from tmp query:", query)
	if err == nil {
		affectedRows, _ = result.RowsAffected()
	}
	return affectedRows, err
}

func generateInsertDstFromTmpSQL(dstTable, tmpTable string, matchColumns []string, insertColumns []string) string {

	insertColumnsQuote := make([]string, len(insertColumns))
	selectColumnsQuote := make([]string, len(insertColumns))
	for idx, columnName := range insertColumns {
		insertColumnsQuote[idx] = pq.QuoteIdentifier(columnName)
		selectColumnsQuote[idx] = fmt.Sprintf("from_table.%s", pq.QuoteIdentifier(columnName))
	}
	insertColumnsSQL := strings.Join(insertColumnsQuote, ",")
	selectColumnsSQL := strings.Join(selectColumnsQuote, ",")

	matchColumnsQuote := make([]string, len(matchColumns))
	onColumnsQuote := make([]string, len(matchColumns))
	isNullColumnsQuote := make([]string, len(matchColumns))
	for idx, columnName := range matchColumns {
		matchColumnsQuote[idx] = pq.QuoteIdentifier(columnName)
		onColumnsQuote[idx] = fmt.Sprintf("into_table.%s = from_table.%s", pq.QuoteIdentifier(columnName), pq.QuoteIdentifier(columnName))
		isNullColumnsQuote[idx] = fmt.Sprintf("into_table.%s IS NULL", pq.QuoteIdentifier(columnName))
	}
	matchColumnsSQL := strings.Join(matchColumnsQuote, ",")
	onColumnsSQL := strings.Join(onColumnsQuote, " AND ")
	isNullColumnsSQL := strings.Join(isNullColumnsQuote, " AND ")

	query := fmt.Sprintf(`INSERT INTO %s (%s) 
	(SELECT %s FROM 
		(SELECT *, row_number() OVER (PARTITION BY %s) AS gpss_row_number FROM %s) 
	AS from_table 
	LEFT OUTER JOIN %s into_table 
	ON %s WHERE %s AND gpss_row_number = 1)`,
		dstTable,
		insertColumnsSQL,
		selectColumnsSQL,
		matchColumnsSQL,
		tmpTable,
		dstTable,
		onColumnsSQL,
		isNullColumnsSQL)
	return query
}

func insertDstFromTmp(dstTable, tmpTable string, matchColumns []string, insertColumns []string, tx *sql.Tx) (int64, error) {
	affectedRows := int64(0)

	query := generateInsertDstFromTmpSQL(dstTable, tmpTable, matchColumns, insertColumns)
	result, err := tx.Exec(query)
	log.Println("insert dst from tmp query:", query)
	if err == nil {
		affectedRows, _ = result.RowsAffected()
	}
	return affectedRows, err
}

func truncateTmpTable(tmpTable string, tx *sql.Tx) error {
	action := fmt.Sprintf("TRUNCATE TABLE %s", tmpTable)
	_, err := tx.Exec(action)
	return err
}

func (s *server) Close(ctx context.Context, request *api.CloseRequest) (*api.TransferStats, error) {
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	err = session.Finish()
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if session.affectedRows != session.dataCount {
		log.Println("Please use following query to access the detailed error")
		log.Printf("select * from gp_read_error_log('%s') where cmdtime >= to_timestamp('%d') and cmdtime <= to_timestamp('%d')",
			session.extTableName,
			session.operationStartTime,
			session.operationEndTime)
	}
	return &api.TransferStats{SuccessCount: session.affectedRows, ErrorCount: session.dataCount - session.affectedRows}, nil
}

// ListSchema lists all available schemas in a database
func (s *server) ListSchema(ctx context.Context, request *api.ListSchemaRequest) (*api.Schemas, error) {
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	sql := `
		SELECT n.nspname AS "Name",
		pg_catalog.pg_get_userbyid(n.nspowner) AS "Owner"
		FROM pg_catalog.pg_namespace n
		WHERE n.nspname !~ '^pg_' AND n.nspname !~ '^gp_' AND n.nspname != 'information_schema'
		ORDER BY 1;
	`
	rows, err := session.DB.Query(sql)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer rows.Close()

	schemas := api.Schemas{}
	for rows.Next() {
		var schema api.Schema
		if err := rows.Scan(&schema.Name, &schema.Owner); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		schemas.Schemas = append(schemas.Schemas, &schema)
	}
	if err := rows.Err(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &schemas, nil
}

// ListTable lists all tables and views in a schema
func (s *server) ListTable(ctx context.Context, request *api.ListTableRequest) (*api.Tables, error) {
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	if request.Schema == "" {
		request.Schema = "public"
	}

	sql := `
		SELECT c.relname as "Name",
		CASE c.relkind 
			WHEN 'r' THEN 'table' 
			WHEN 'v' THEN 'view' 
			WHEN 'i' THEN 'index' 
			WHEN 'S' THEN 'sequence' 
			WHEN 's' THEN 'special' 
		END as "Type"
		FROM pg_catalog.pg_class c
		LEFT JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
		WHERE c.relkind IN ('r','')
			AND c.relstorage IN ('h', 'a', 'c', '')
			AND n.nspname = $1;
	`
	rows, err := session.DB.Query(sql, request.Schema)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	defer rows.Close()

	tables := api.Tables{}
	for rows.Next() {
		var table api.TableInfo
		var tabletype string
		if err := rows.Scan(&table.Name, &tabletype); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		switch tabletype {
		case "table":
			table.Type = api.RelationType_Table
		case "view":
			table.Type = api.RelationType_View
		case "index":
			table.Type = api.RelationType_Index
		case "sequence":
			table.Type = api.RelationType_Sequence
		case "special":
			table.Type = api.RelationType_Special
		default:
			table.Type = api.RelationType_Other
		}
		tables.Tables = append(tables.Tables, &table)
	}
	if err := rows.Err(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &tables, nil
}

func checkTableExist(schemaName, tableName string, db *sql.DB) (bool, error) {
	if len(schemaName) == 0 {
		return false, fmt.Errorf("SchemaName is required")
	}
	if len(tableName) == 0 {
		return false, fmt.Errorf("TableName is required")
	}

	sql := `SELECT c.oid
	FROM pg_catalog.pg_class c
	LEFT JOIN pg_catalog.pg_namespace n 
	ON n.oid = c.relnamespace
	WHERE c.relname = $1
	AND n.nspname = $2
	`

	rs, err := db.Query(sql, tableName, schemaName)
	if err != nil {
		return false, err
	}
	defer rs.Close()
	return rs.Next(), nil
}

func describeTable(tableName string, db *sql.DB) ([]*sql.ColumnType, error) {
	rows, err := db.Query("SET OPTIMIZER = OFF; SELECT * FROM " + tableName + " LIMIT 0;")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return types, nil
}

// DescribeTable decribes table metadata(column name and column type)
func (s *server) DescribeTable(ctx context.Context, request *api.DescribeTableRequest) (*api.Columns, error) {
	session, err := getSessionByID(request.Session)
	if err != nil {
		return nil, err
	}

	dstSchemaTableName := fmt.Sprintf("%s.%s", pq.QuoteIdentifier(request.SchemaName), pq.QuoteIdentifier(request.TableName))
	ok, err := checkTableExist(request.SchemaName, request.TableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+dstSchemaTableName)
	}

	var columns api.Columns
	types, err := describeTable(dstSchemaTableName, session.DB)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	for _, column := range types {
		precision, scale, hasPrecisionScale := column.DecimalSize()
		length, hasLength := column.Length()
		nullable, hasNull := column.Nullable()
		columns.Columns = append(columns.Columns, &api.ColumnInfo{
			Name:              column.Name(),
			HasLength:         hasLength,
			Length:            length,
			HasPrecisionScale: hasPrecisionScale,
			Precision:         precision,
			Scale:             scale,
			DatabaseType:      column.DatabaseTypeName(),
			HasNullable:       hasNull,
			Nullable:          nullable,
		})
	}

	return &columns, nil
}
