package controller

import (
	"bytes"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"log"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"golang.org/x/net/context"

	protobuf "github.com/golang/protobuf/ptypes/empty"
	"github.com/pkg/errors"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/controller/executor"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

type GpssServer struct {
	helper        CheckRequestHelper
	manager       SessionManager
	gpfdistServer gpfdist.Server

	GpfdistAddress   string
	GpssPrefix       string
	GpfdistEncrypted bool
	ReuseTables      bool
}

func NewGpssServer() *GpssServer {
	return &GpssServer{
		helper:     NewCheckRequestHelper(),
		manager:    GlobalSessionManager,
		GpssPrefix: "gpss",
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
	// TODO handle err from Begin()
	var _ = conn.Begin()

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
		// TODO handle err
		var _ = conn.Commit()
		err = execPrePostSQL(postSQL, conn)
	} else {
		// TODO handle err
		var _ = conn.Rollback()
	}
}

func (s *GpssServer) getTmpTableName(request *api.OpenRequest) string {
	hasher := md5.New()
	hasher.Write([]byte(s.GpfdistAddress))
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
		Encrypted:            s.GpfdistEncrypted,
		Option:               "formatter='protobuf_in'",
		Format:               "CUSTOM",
		Address:              s.GpfdistAddress,
		AppPrefix:            s.GpssPrefix,
		ErrorLimitCount:      errorLimitCount,
		ErrorLimitPercentage: errorLimitPercentage,
		RandomExtTable:       !s.ReuseTables,
	}
	// TODO handle err
	var _ = extTableDesc.DecideDestSchemaAndTable(request.StagingSchema)

	columns := getRefColumns(request)
	if err := tableContainsColumns(request.SchemaName, request.TableName, columns, conn); err != nil {
		return "", err
	}

	// TODO handle err
	exttableName, _ := exttable.CreateExtTable(extTableDesc, conn, false)
	return exttableName, nil
}

func (s *GpssServer) prepareTempTable(request *api.OpenRequest, conn db.GPDBConnection) (string, error) {
	tmpTableNameRaw := s.getTmpTableName(request)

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

// Wrap execXXX for monkey patch
func asyncExecInsert(table, extTable string, columns []string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(table, extTable, conn)
	ex := executor.NewInsertExecutor(extparams, columns, columns, "")

	go execInsert(ex, postSQL, task, conn)
}

func asyncExecUpdate(table, extTable string, match []string, update []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(table, extTable, conn)
	ex := executor.NewUpdateExecutor(extparams, match, update, condition)
	go execUpdate(ex, postSQL, task, conn)
}

func asyncExecMerge(dstTable, tmpTable, extTable string, match []string, update []string, insert []string, condition string, postSQL string, task *LoadTask, conn db.GPDBConnection) {
	extparams := executor.NewExternalTableParameter(dstTable, extTable, conn)
	ex := executor.NewMergeExecutor(false, extparams, tmpTable, match, update, insert, insert, condition, "")
	go execMerge(ex, postSQL, task, conn)
}

func execPrePostSQL(sql string, conn db.GPDBConnection) error {
	if sql == "" {
		return nil
	}
	_, err := conn.Exec(sql)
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

	s.gpfdistServer.AddFlow(s.GpssPrefix, extSchemaTableName, session.dataFlow)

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
			_, err := session.conn.Exec(sql)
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
	data := make([][]byte, len(rows))
	for i, row := range rows {
		len := ProtobufHeaderLength()
		header := make([]byte, len)
		ProtobufHeader(row.Data, header)
		data[i] = append(header, row.Data...)
	}
	flowData := flow.DefaultFlowData{
		Data: data,
	}
	rowsSent := int64(0)
	for !task.QueryFinished() {
		rowsSent = session.dataFlow.Put(&flowData, context.Background())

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
	// close DataFlow to notify relavent gpfdist goroutines termination.
	session.dataFlow.Close()
	task := session.task
	err := task.Close()

	s.gpfdistServer.DeleteFlow(s.GpssPrefix, task.GetExtTable())

	stats := &api.TransferStats{}
	if request.MaxErrorRows != 0 {
		errorLogSQL := exttable.GetErrorLogSQL(task.GetExtTable(), task.operationStartTime,
			task.operationEndTime)
		if request.MaxErrorRows > 0 {
			errorLogSQL += fmt.Sprintf(" LIMIT %d", request.MaxErrorRows)
		}
		errLog := []exttable.ExtTableErrLog{}
		session.conn.Select(&errLog, errorLogSQL)
		rowCnt := len(errLog)
		stats.ErrorRows = make([]string, rowCnt)
		for i := 0; i < rowCnt; i++ {
			stats.ErrorRows[i] = fmt.Sprintf("%v", errLog[i])
		}
	}

	if !s.ReuseTables {
		// TODO handle err
		var _ = exttable.DropExternalTable(task.GetExtTable(), session.conn)
	}

	if err != nil {
		var errMsg = bytes.Buffer{}
		errMsg.WriteString(err.Error())
		for _, msg := range stats.ErrorRows {
			errMsg.WriteString("\nError row: ")
			errMsg.WriteString(msg)
		}
		return nil, status.Error(codes.Internal, errMsg.String())
	}
	if task.affectedRows != task.dataCount && s.ReuseTables {
		sql := exttable.GetErrorLogSQL(task.extTableName, task.operationStartTime, task.operationEndTime)
		log.Printf("Please use following query to access the detailed error:\n%s", sql)
	}
	stats.SuccessCount = task.affectedRows
	stats.ErrorCount = task.dataCount - task.affectedRows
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
