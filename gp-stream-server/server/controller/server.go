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

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	protobuf "github.com/golang/protobuf/ptypes/empty"
	"github.com/pkg/errors"

	"github.com/pivotal/gp-stream-server/server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/controller/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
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
	manager: GlobalSessionManager,
}

var gpkafkaServer = &GpkafkaServer{}

func grpcInterceptor(ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (resp interface{}, err error) {
	writereq, ok := req.(*api.WriteRequest)

	p, _ := peer.FromContext(ctx)
	if ok {
		gplog.Info("Before: %v, %v, %v, %v", p.Addr, info.FullMethod, writereq.Session, len(writereq.Rows))
	} else {
		gplog.Info("Before: %v, %v, %v", p.Addr, info.FullMethod, req)
	}
	resp, err = handler(ctx, req)
	gplog.Info("After: %v, %v, %v, %v", p.Addr, info.FullMethod, resp, err)
	return resp, err
}

// Run
func Run(conf *server.Config) {
	grpcaddr := conf.GrpcAddress()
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
	api.RegisterGpkafkaServer(ser, gpkafkaServer)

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

func execInsert(ex executor.InsertExecutor, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	var err error
	if err := task.StartQuery(); err != nil {
		gplog.Info("execInsert start err: %v", err)
		return
	}

	defer func() {
		task.EndQuery(err)
	}()

	result, err := ex.ExecInsert()
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		task.affectedRows = affectedRows
		err = execPrePostSQL(postSQL, conn)
	}
	gplog.Info("execInsert end err: %v", err)
}

func execUpdate(ex executor.UpdateExecutor, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	var err error
	if err := task.StartQuery(); err != nil {
		gplog.Info("execUpdate start err: %v", err)
		return
	}

	defer func() {
		task.EndQuery(err)
	}()

	result, err := ex.ExecUpdate()
	if err == nil {
		affectedRows, _ := result.RowsAffected()
		task.affectedRows = affectedRows
		err = execPrePostSQL(postSQL, conn)
	}
	gplog.Info("execUpdate end err: %v", err)
}

func execMerge(ex executor.MergeExecutor, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	var err error
	if err := task.StartQuery(); err != nil {
		gplog.Info("execMerge start err: %v", err)
		return
	}

	defer func() {
		task.EndQuery(err)
	}()

	commit := false
	conn.Connection().MustBegin()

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
			task.affectedRows = updateAffecteRows + insertAffecteRows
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
		conn.Connection().MustCommit()
		err = execPrePostSQL(postSQL, conn)
	} else {
		conn.Connection().MustRollback()
	}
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

func (s *GpssServer) PrepareExtTable(request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
	ok, err := conn.CheckTableExist(request.SchemaName, request.TableName)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.Errorf("Table not found: %s", db.GetQuotedSchemaTable(request.SchemaName, request.TableName))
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
	if err := tableContainsColumns(request.SchemaName, request.TableName, columns, conn); err != nil {
		return "", err
	}

	exttableName := exttable.CreateExtTable(extTableDesc, conn)
	return exttableName, nil
}

func (s *GpssServer) prepareTempTable(request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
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

// Wrap execXXX for monkey patch
func asyncExecInsert(table, extTable string, columns []string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	ex := executor.NewInsertExecutor(table, extTable, columns, conn)
	go execInsert(ex, postSQL, task, conn)
}

func asyncExecUpdate(table, extTable string, match []string, update []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	ex := executor.NewUpdateExecutor(table, extTable, match, update, condition, conn)
	go execUpdate(ex, postSQL, task, conn)
}

func asyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	ex := executor.NewMergeExecutor(dstTable, tmpTable, extTable, match, update, insert, condition, conn)
	go execMerge(ex, postSQL, task, conn)
}

func execPrePostSQL(sql string, conn db.GPDBConnection) error {
	if sql == "" {
		return nil
	}
	_, err := conn.ExecuteSQL(sql)
	return err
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

	task := session.task
	err = task.Open()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	extSchemaTableName, err := s.PrepareExtTable(request, session.conn)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	task.SetExtTable(extSchemaTableName)

	tmpSchemaTableName := ""
	_, ok = request.Option.(*api.OpenRequest_MergeOption)
	if ok {
		tmpSchemaTableName, err = s.prepareTempTable(request, session.conn)
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	//TODO: move flow manager out of session manager
	s.manager.RegisterFlow(task.DataFlow, extSchemaTableName)

	preSQL := request.GetPreSQL()
	postSQL := request.GetPostSQL()

	if err := execPrePostSQL(preSQL, session.conn); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	dstSchemaTableName := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		// Truncate the dest table if required
		if option.InsertOption.TruncateTable {
			sql := fmt.Sprintf("TRUNCATE %s", dstSchemaTableName)
			_, err := session.conn.ExecuteSQL(sql)
			if err != nil {
				return nil, status.Error(codes.Internal, err.Error())
			}
		}
		asyncExecInsert(dstSchemaTableName, extSchemaTableName, option.InsertOption.InsertColumns,
			postSQL, task, session.conn)
	case *api.OpenRequest_UpdateOption:
		asyncExecUpdate(dstSchemaTableName, extSchemaTableName, option.UpdateOption.MatchColumns,
			option.UpdateOption.UpdateColumns, option.UpdateOption.Condition,
			postSQL, task, session.conn)
	case *api.OpenRequest_MergeOption:
		asyncExecMerge(dstSchemaTableName, tmpSchemaTableName, extSchemaTableName,
			option.MergeOption.MatchColumns, option.MergeOption.UpdateColumns,
			option.MergeOption.InsertColumns, option.MergeOption.Condition,
			postSQL, task, session.conn)
	}

	return &protobuf.Empty{}, nil
}

func (s *GpssServer) Write(ctx context.Context, request *api.WriteRequest) (*protobuf.Empty, error) {
	if err := s.helper.CheckWriteRequest(request); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	task := session.task
	if task.err != nil {
		return nil, status.Error(codes.Internal, task.err.Error())
	}

	if err := task.StartWriter(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	rows := request.Rows
	data := make([][]byte, len(rows))
	for i, row := range rows {
		data[i] = row.Data
	}
	rowsSent := int64(0)

	for !task.QueryFinished() {
		rowsSent = task.DataFlow.Put(data)

		// break when flow is closed or write successfully
		if rowsSent != 0 {
			break
		}
	}

	task.EndWriter(rowsSent)

	if task.err != nil {
		return nil, status.Error(codes.Internal, task.err.Error())
	}

	return &protobuf.Empty{}, nil
}

func (s *GpssServer) Close(ctx context.Context, request *api.CloseRequest) (*api.TransferStats, error) {
	if err := s.helper.CheckCloseRequest(request); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	if err := session.task.Close(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	task := session.task
	if task.affectedRows != task.dataCount {
		log.Println("Please use following query to access the detailed error")
		log.Printf("select * from gp_read_error_log('%s') where cmdtime >= to_timestamp('%d') and cmdtime <= to_timestamp('%d')",
			task.extTableName,
			task.operationStartTime,
			task.operationEndTime)
	}
	return &api.TransferStats{SuccessCount: task.affectedRows, ErrorCount: task.dataCount - task.affectedRows}, nil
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
