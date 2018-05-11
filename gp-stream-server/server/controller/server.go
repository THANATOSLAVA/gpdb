package controller

import (
	"crypto/md5"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"io/ioutil"
	"log"
	"net"
	"sync/atomic"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	protobuf "github.com/golang/protobuf/ptypes/empty"

	api "github.com/greenplum-db/gpss/server/api/proto/go"
	"github.com/greenplum-db/gpss/server/controller/executor"
	"github.com/greenplum-db/gpss/utils/db"
	"github.com/greenplum-db/gpss/utils/exttable"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/reflection"
)

var GpssPrefix = "gpss"
var GpfdistAddress = ""
var GpfdistEncrypted = false

type GpssServer struct {
	helper  CheckRequestHelper
	manager SessionManager
}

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
var S = &GpssServer{
	helper:  NewCheckRequestHelper(),
	manager: GetSessionManager(),
}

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

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *GpssServer) Connect(ctx context.Context, request *api.ConnectRequest) (*api.Session, error) {
	sessid, err := s.manager.NewSession(request.DB, request.Username, request.Host, int(request.Port))
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	return &api.Session{ID: sessid}, nil
}

// Close frees all resources allocated for a session.
func (s *GpssServer) Disconnect(ctx context.Context, session *api.Session) (*protobuf.Empty, error) {
	err := s.manager.DelSession(session.ID)
	if err != nil {
		err = status.Error(codes.Internal, err.Error())
	}
	return &protobuf.Empty{}, err
}

func execInsert(ex executor.InsertExecutor, session *Session) {
	defer session.QueryGroup.Done()

	session.operationStartTime = int32(time.Now().Unix())

	result, err := ex.ExecInsert()
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		session.affectedRows = affectedRows
	}
	log.Println("execInsert: ", err)
	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.StatusChannel <- err
	session.queryDone = true
}

func execUpdate(ex executor.UpdateExecutor, session *Session) {
	defer session.QueryGroup.Done()

	session.operationStartTime = int32(time.Now().Unix())

	result, err := ex.ExecUpdate()
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		session.affectedRows = affectedRows
	}
	log.Println("execUpdate err:", err)
	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.StatusChannel <- err
	session.queryDone = true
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

func getRefColumns(request *api.OpenRequest) []string {
	var columns []string
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		columns = option.InsertOption.InsertColumns
	case *api.OpenRequest_UpdateOption:
		columns = append(option.UpdateOption.MatchColumns, option.UpdateOption.UpdateColumns...)
	case *api.OpenRequest_MergeOption:
		columns = append(append(option.MergeOption.InsertColumns, option.MergeOption.MatchColumns...), option.MergeOption.UpdateColumns...)
	}
	return columns
}

func tableContainsColumns(schemaName string, tableName string, columns []string, conn db.GPDBConnection) error {
	types, err := conn.DescribeTable(schemaName, tableName)
	if err != nil {
		return err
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

func createTmpTable(request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
	tmpTableNameRaw := getTmpTableName(request)

	var tmpSchemaRaw string
	if request.StagingSchema != "" {
		tmpSchemaRaw = request.StagingSchema
	} else {
		tmpSchemaRaw = request.SchemaName
	}

	_, err := conn.CheckTableExist(tmpSchemaRaw, tmpTableNameRaw)
	if err != nil {
		return "", err
	}

	destTable := db.GetQuotedSchemaTable(tmpSchemaRaw, tmpTableNameRaw)
	srcTable := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)
	sql := fmt.Sprintf("CREATE TABLE %s (LIKE %s)", destTable, srcTable)
	_, err = conn.ExecuteSQL(sql)
	if err != nil {
		return "", err
	}
	return destTable, nil
}

func execMerge(ex executor.MergeExecutor, session *Session) {
	defer session.QueryGroup.Done()

	session.operationStartTime = int32(time.Now().Unix())
	commit := false
	session.conn.Connection().MustBegin()

	result, err := ex.ExecInsertIntoTemp()
	log.Printf("Insert query result %v\n", result)
	log.Println("execInsert: ", err)
	var updateAffecteRows, insertAffecteRows int64
	result, err = ex.ExecUpdateDestFromTemp()
	//update
	if err == nil {
		updateAffecteRows, _ = result.RowsAffected()
		//insert
		result, err = ex.ExecInsertDestFromTemp()
		if err == nil {
			insertAffecteRows, _ = result.RowsAffected()
			session.affectedRows = updateAffecteRows + insertAffecteRows
			err = ex.ExecTruncateTempTable()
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
		session.conn.Connection().MustCommit()
	} else {
		session.conn.Connection().MustRollback()
	}

	session.operationEndTime = int32(time.Now().Unix() + 1)

	session.err = err
	session.StatusChannel <- err
	session.queryDone = true

}

// Prepare prepares Session for read or write operation.
func (s *GpssServer) Open(ctx context.Context, request *api.OpenRequest) (*protobuf.Empty, error) {
	err := s.helper.CheckOpenRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	// Ensure there's only one query is running for each session
	if !session.Prepare() {
		return nil, status.Error(codes.Internal, "Session is already opened")
	}

	dstSchemaTableName := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)
	ok, err = session.conn.CheckTableExist(request.SchemaName, request.TableName)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+dstSchemaTableName)
	}

	errorLimitCount, errorLimitPercentage := getErrorLimit(request)
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         request.SchemaName,
		SourceTable:          request.TableName,
		DestSchema:           "",
		DestTable:            "",
		Encrypted:            GpfdistEncrypted,
		Option:               "formatter='protobuf_in'",
		Format:               "CUSTOM",
		Address:              GpfdistAddress,
		AppPrefix:            GpssPrefix,
		ErrorLimitCount:      errorLimitCount,
		ErrorLimitPercentage: errorLimitPercentage,
	}
	extTableDesc.DecideDestSchemaAndTable(request.StagingSchema)

	columns := getRefColumns(request)
	if err := tableContainsColumns(request.SchemaName, request.TableName, columns, session.conn); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	extSchemaTableName := exttable.CreateExtTable(extTableDesc, session.conn)
	session.extTableName = extSchemaTableName

	s.manager.RegisterChannel(extSchemaTableName, session.DataChannel)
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
		tmpSchemaTableName, err := createTmpTable(request, session.conn)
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
	ex := executor.NewInsertExecutor(table, extTable, columns, session.conn)
	go execInsert(ex, session)
}

func asyncExecUpdate(table, extTable string, match []string, update []string, condition string, session *Session) {
	session.QueryGroup.Add(1)
	ex := executor.NewUpdateExecutor(table, extTable, match, update, condition, session.conn)
	go execUpdate(ex, session)
}

func asyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, session *Session) {
	session.QueryGroup.Add(1)
	ex := executor.NewMergeExecutor(dstTable, tmpTable, extTable, match, update, insert, condition, session.conn)
	go execMerge(ex, session)
}

func (s *GpssServer) Write(ctx context.Context, request *api.WriteRequest) (*protobuf.Empty, error) {
	err := s.helper.CheckWriteRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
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

func (s *GpssServer) Close(ctx context.Context, request *api.CloseRequest) (*api.TransferStats, error) {
	err := s.helper.CheckCloseRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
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
func (s *GpssServer) ListSchema(ctx context.Context, request *api.ListSchemaRequest) (*api.Schemas, error) {
	err := s.helper.CheckListSchemaRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	dbschemas, err := session.conn.ListSchema()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	schemas := api.Schemas{}
	for _, dbschema := range dbschemas {
		schema := api.Schema{Name: dbschema.Name, Owner: dbschema.Owner}
		schemas.Schemas = append(schemas.Schemas, &schema)
	}
	return &schemas, nil
}

// ListTable lists all tables and views in a schema
func (s *GpssServer) ListTable(ctx context.Context, request *api.ListTableRequest) (*api.Tables, error) {
	err := s.helper.CheckListTableRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	dbtables, err := session.conn.ListTable(request.Schema)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	tables := api.Tables{}
	for _, dbtable := range dbtables {
		var table api.TableInfo
		table.Name = dbtable.Name
		switch dbtable.Type {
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

	return &tables, nil
}

// DescribeTable decribes table metadata(column name and column type)
func (s *GpssServer) DescribeTable(ctx context.Context, request *api.DescribeTableRequest) (*api.Columns, error) {
	err := s.helper.CheckDescribeTableRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	ok, err = session.conn.CheckTableExist(request.SchemaName, request.TableName)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if !ok {
		dstSchemaTableName := fmt.Sprintf("%s.%s", request.SchemaName, request.TableName)
		return nil, status.Error(codes.InvalidArgument, "Table not found: "+dstSchemaTableName)
	}

	var columns api.Columns
	types, err := session.conn.DescribeTable(request.SchemaName, request.TableName)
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
