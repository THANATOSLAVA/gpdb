package controller

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	protobuf "github.com/golang/protobuf/ptypes/empty"

	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var (
	serverFPool *format.FPool
)

type GpssServer struct {
	helper       CheckRequestHelper
	serverHelper ServerHelper
	manager      SessionManager
	flowManager  flow.FlowManager

	GpssPrefix string

	config *common.Config
}

func NewGpssServer() *GpssServer {
	return &GpssServer{
		helper:       NewCheckRequestHelper(),
		serverHelper: NewServerHelper(),
		manager:      GlobalSessionManager,
		GpssPrefix:   "gpss",
		config:       &common.Config{},
	}
}

type Operation int

// operation enum
const (
	Insert = iota
	Update = iota
	Merge  = iota
)

// Open establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *GpssServer) Connect(ctx context.Context, request *api.ConnectRequest) (*api.Session, error) {
	sessid, err := s.manager.NewSession(request.DB, request.Username, request.Password, request.Host, int(request.Port))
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

func (s *GpssServer) getTmpTableName(request *api.OpenRequest) (string, error) {
	hasher := md5.New()
	if _, err := hasher.Write([]byte(s.config.GpfdistAddress())); err != nil {
		return "", err
	}
	if _, err := hasher.Write([]byte(request.SchemaName)); err != nil {
		return "", err
	}
	if _, err := hasher.Write([]byte(request.TableName)); err != nil {
		return "", err
	}
	result := hasher.Sum(nil)
	return "gpsstmp_" + hex.EncodeToString(result), nil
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

func (s *GpssServer) prepareTempTable(request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
	tmpTableNameRaw, err := s.getTmpTableName(request)
	if err != nil {
		return "", err
	}

	var tmpSchemaRaw string
	if request.StagingSchema != "" {
		tmpSchemaRaw = request.StagingSchema
	} else {
		tmpSchemaRaw = request.SchemaName
	}

	ok, err := conn.CheckTableExist(tmpSchemaRaw, tmpTableNameRaw)
	if err != nil {
		return "", err
	}

	destTable := db.GetQuotedSchemaTable(tmpSchemaRaw, tmpTableNameRaw)
	srcTable := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)

	if !ok {
		sql := fmt.Sprintf("CREATE TABLE %s (LIKE %s)", destTable, srcTable)
		_, err = conn.Exec(sql)
		if err != nil {
			return "", err
		}
	}

	return destTable, nil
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

	extSchemaTableName, err := s.serverHelper.PrepareExtTable(s, request, session.conn)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	tmpSchemaTableName := ""
	_, ok = request.Option.(*api.OpenRequest_MergeOption)
	if ok {
		tmpSchemaTableName, err = s.prepareTempTable(request, session.conn)
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	task := session.task
	err = task.Open()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	task.SetExtTable(extSchemaTableName)
	s.flowManager.Add(s.GpssPrefix, extSchemaTableName, task.dataFlow)

	preSQL := request.GetPreSQL()
	postSQL := request.GetPostSQL()

	if err := s.serverHelper.ExecPrePostSQL(preSQL, session.conn); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	dstSchemaTableName := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		// Truncate the dest table if required
		if option.InsertOption.TruncateTable {
			sql := fmt.Sprintf("TRUNCATE %s", dstSchemaTableName)
			_, err := session.conn.Exec(sql)
			if err != nil {
				return nil, status.Error(codes.Internal, err.Error())
			}
		}
		s.serverHelper.AsyncExecInsert(dstSchemaTableName, extSchemaTableName, option.InsertOption.InsertColumns,
			postSQL, task, session.conn)
	case *api.OpenRequest_UpdateOption:
		s.serverHelper.AsyncExecUpdate(dstSchemaTableName, extSchemaTableName, option.UpdateOption.MatchColumns,
			option.UpdateOption.UpdateColumns, option.UpdateOption.Condition,
			postSQL, task, session.conn)
	case *api.OpenRequest_MergeOption:
		s.serverHelper.AsyncExecMerge(dstSchemaTableName, tmpSchemaTableName, extSchemaTableName,
			option.MergeOption.MatchColumns, option.MergeOption.UpdateColumns,
			option.MergeOption.InsertColumns, option.MergeOption.Condition,
			postSQL, task, session.conn)
	}

	return &protobuf.Empty{}, nil
}

func ProtobufHeaderLength() int {
	return 8
}

func ProtobufHeader(data []byte, header []byte) {
	var customFormatMagic = 0x12345678
	binary.LittleEndian.PutUint32(header, uint32(customFormatMagic))
	binary.LittleEndian.PutUint32(header[4:], uint32(len(data)))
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
	data := make([]*format.FData, len(rows))
	for i, row := range rows {
		len := ProtobufHeaderLength()
		header := make([]byte, len)
		ProtobufHeader(row.Data, header)
		fdata := serverFPool.Get()
		data[i] = fdata.Write(append(header, row.Data...))
	}
	flowData := flow.DefaultFlowData{
		Data: data,
	}
	rowsSent := int64(0)
	for !task.QueryFinished() {
		ctx2, _ := context.WithTimeout(ctx, time.Second)
		rowsSent = task.dataFlow.Put(&flowData, ctx2)

		// break when flow is closed or write successfully
		if rowsSent != 0 {
			break
		}
	}

	if err := task.EndWriter(rowsSent); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	if task.err != nil {
		return nil, status.Error(codes.Internal, task.err.Error())
	}

	return &protobuf.Empty{}, nil
}

// TODO: remove this function and use GetRejected() of ExternalTableEngine when merging
// external engine for data API
func getErrorCount(conn db.GPDBConnection, quotedExtTable, startTime, endTime string) (errorCount int64, err error) {
	sql := fmt.Sprintf(`SELECT COUNT(*) FROM gp_read_error_log('%s')`, quotedExtTable)
	if startTime != "" {
		sql += fmt.Sprintf(` WHERE cmdtime >= '%v'`, startTime)
		if endTime != "" {
			sql += fmt.Sprintf(` AND cmdtime <= '%v'`, endTime)
		}
	}
	err = conn.Get(&errorCount, sql)
	return
}

func (s *GpssServer) Close(ctx context.Context, request *api.CloseRequest) (*api.TransferStats, error) {
	if err := s.helper.CheckCloseRequest(request); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	task := session.task
	if request.Abort {
		task.AbortQuery()
	}
	err := task.Close()

	s.flowManager.Delete(s.GpssPrefix, task.GetExtTable())

	stats := &api.TransferStats{}

	if !task.QueryAborted() && request.MaxErrorRows != 0 {
		errorLogSQL := exttable.GetErrorLogSQL(task.GetExtTable(), task.operationStartTime,
			task.operationEndTime)
		if request.MaxErrorRows > 0 {
			errorLogSQL += fmt.Sprintf(" LIMIT %d", request.MaxErrorRows)
		}
		errLog := []exttable.ExtTableErrLog{}
		if err := session.conn.Select(&errLog, errorLogSQL); err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
		rowCnt := len(errLog)
		stats.ErrorRows = make([]string, rowCnt)
		for i := 0; i < rowCnt; i++ {
			stats.ErrorRows[i] = fmt.Sprintf("%v", errLog[i])
		}
	}

	if !s.config.ReuseTables() {
		// TODO handle err
		var _ = exttable.DropExternalTable(task.GetExtTable(), session.conn)
	}

	// if error on task.close()
	if err != nil {
		var errMsg = bytes.Buffer{}
		errMsg.WriteString(err.Error())
		for _, msg := range stats.ErrorRows {
			errMsg.WriteString("\nError row: ")
			errMsg.WriteString(msg)
		}
		return nil, status.Error(codes.Internal, errMsg.String())
	}

	stats.ErrorCount, err = getErrorCount(session.conn, task.extTableName, task.operationStartTime, task.operationEndTime)
	if err != nil {
		return nil, status.Error(codes.Internal, "Fail to get error count")
	}
	if stats.ErrorCount > 0 && s.config.ReuseTables() {
		sql := exttable.GetErrorLogSQL(task.extTableName, task.operationStartTime, task.operationEndTime)
		log.Printf("Please use following query to access the detailed error:\n%s", sql)
	}
	stats.SuccessCount = task.dataCount - stats.ErrorCount

	return stats, nil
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

func init() {
	serverFPool = format.NewFPool()
}
