package controller

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"

	"google.golang.org/grpc/metadata"

	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"context"

	protobuf "github.com/golang/protobuf/ptypes/empty"

	"google.golang.org/grpc/peer"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/dataconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var (
	serverFPool *format.FPool
)

type peerInfo struct {
	sessionIDs         []string
	healthCheckEnabled bool
}

// GpssServer serves the dataapi RPC call
type GpssServer struct {
	helper        CheckRequestHelper
	serverHelper  ServerHelper
	manager       SessionManager
	gpfdistServer gpfdist.Server

	GpssPrefix string

	config *common.Config
	// map peerAddr to healthCheckInfo
	peers sync.Map
}

// NewGpssServer creates a GpssServer instance
func NewGpssServer(gpfdistServer gpfdist.Server, config *common.Config) *GpssServer {
	return &GpssServer{
		helper:        NewCheckRequestHelper(),
		serverHelper:  NewServerHelper(),
		manager:       NewSessionManager(),
		GpssPrefix:    "gpss",
		config:        config,
		gpfdistServer: gpfdistServer,
	}
}

// Operation represents session operation type: insert/update/merge
type Operation int

// Connect establishes a connection to GreenplumDB cluster,
// and returns Session object.
func (s *GpssServer) Connect(ctx context.Context, request *api.ConnectRequest) (*api.Session, error) {
	if err := s.helper.CheckConnectRequest(request); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, err := s.manager.NewSession(request.DB, request.Username, request.Password, request.Host, int(request.Port), request.GetSessionTimeout(), s.config.GetDatabaseClientSSLConfig())
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	if peer, ok := peer.FromContext(ctx); ok {
		peerAddr := peer.Addr.String()
		if pInfo, found := s.peers.Load(peerAddr); found {
			info := pInfo.(*peerInfo)
			info.sessionIDs = append(info.sessionIDs, session.ID)
		}
	}

	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: s.config.GpfdistAddress(),
			GpfdistEncrypt: s.config.GpfdistUseSSL(),
			Prefix:         s.GpssPrefix,
			JobKey:         session.ID,
			ServerID:       s.config.GetServerID(),
		},
		Reuse: s.config.ReuseTables(),
	}
	session.task.loadEngine = ext.NewExternalTableEngine(session.conn, engineConfig)

	return &api.Session{ID: session.ID}, nil
}

// Disconnect frees all resources allocated for a session.
func (s *GpssServer) Disconnect(ctx context.Context, session *api.Session) (*protobuf.Empty, error) {
	gpss.Glogger.Infof("session:%s disconnected", session.ID)
	err := s.manager.DelSession(session.ID)
	if err != nil {
		err = status.Error(codes.Internal, err.Error())
	}
	return &protobuf.Empty{}, err
}

func execPrePostSQL(sql string, conn db.GPDBConnection) error {
	if sql == "" {
		return nil
	}
	_, err := conn.Exec(sql)
	return err
}

// Open prepares Session for read or write operation and begin a new trasaction.
func (s *GpssServer) Open(ctx context.Context, request *api.OpenRequest) (*protobuf.Empty, error) {
	err := s.helper.CheckOpenRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	gpss.Glogger.Debugf("session:%s start to open", request.Session.ID)
	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	config, err := dataconfig.GetDataConfigByOpenRequest(request)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	var dataFormat format.Container
	dataFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	task := session.task

	gpss.Glogger.Debugf("session:%s start to init engine executor", request.Session.ID)
	err = task.loadEngine.Init(config, dataFormat)
	if err != nil {
		gpss.Glogger.Errorf("session:%s init engine executor error:%v", request.Session.ID, err)
		return nil, status.Error(codes.Internal, err.Error())
	}
	gpss.Glogger.Debugf("session:%s init engine executor finished", request.Session.ID)

	gpss.Glogger.Debugf("session:%s start to check", request.Session.ID)
	err = task.loadEngine.Check()
	if err != nil {
		gpss.Glogger.Errorf("session:%s check error:%v", request.Session.ID, err)
		return nil, status.Error(codes.Internal, err.Error())
	}
	gpss.Glogger.Debugf("session:%s check finished", request.Session.ID)

	task.config = config
	task.formatter = dataFormat
	err = task.Open()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	uid, err := task.loadEngine.GetEngineUniqueID()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	gpfdistSessionKey := fmt.Sprintf("/%s/%s", s.GpssPrefix, uid)
	gpfdistSession := gpfdist.NewReadSession(gpfdistSessionKey)
	gpfdistSession.SetInput(task.dataFlow)
	s.gpfdistServer.SessionAttach(gpfdistSession)

	preSQL := request.GetPreSQL()
	task.postSQL = request.GetPostSQL()

	gpss.Glogger.Debugf("session:%s start to execute pre sql", request.Session.ID)
	if err := execPrePostSQL(preSQL, session.conn); err != nil {
		gpss.Glogger.Errorf("session:%s execute pre sql error:%v", request.Session.ID, err)
		return nil, status.Error(codes.Internal, err.Error())
	}
	gpss.Glogger.Debugf("session:%s execute pre sql finished", request.Session.ID)

	dstSchemaTableName := db.GetQuotedSchemaTable(request.SchemaName, request.TableName)
	switch option := request.Option.(type) {
	case *api.OpenRequest_InsertOption:
		// Truncate the dest table if required
		if option.InsertOption.TruncateTable {
			gpss.Glogger.Debugf("session:%s start to truncate table", request.Session.ID)
			sql := fmt.Sprintf("TRUNCATE %s", dstSchemaTableName)
			_, err := session.conn.Exec(sql)
			if err != nil {
				gpss.Glogger.Errorf("session:%s truncate table error:%v", request.Session.ID, err)
				return nil, status.Error(codes.Internal, err.Error())
			}
			gpss.Glogger.Debugf("session:%s truncate table finished", request.Session.ID)
		}
	}

	s.serverHelper.AsyncExec(task)

	gpss.Glogger.Debugf("session:%s open finished", request.Session.ID)
	return &protobuf.Empty{}, nil
}

// Write writes data to gpdb table
func (s *GpssServer) Write(ctx context.Context, request *api.WriteRequest) (*protobuf.Empty, error) {
	var err error
	if err = s.helper.CheckWriteRequest(request); err != nil {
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

	if err = task.StartWriter(); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	rows := request.Rows
	data := make([]*format.FData, len(rows))
	for i, row := range rows {
		data[i], err = task.formatter.FormatData(serverFPool, nil, row.Data, nil, nil, "")
		if err != nil {
			return nil, status.Error(codes.Internal, err.Error())
		}
	}

	flowData := flow.DefaultFlowData{
		Data: data,
	}
	rowsSent := int64(0)
	for !task.QueryFinished() {
		ctx2, canl := context.WithTimeout(ctx, time.Second)
		defer canl()
		rowsSent = task.dataFlow.Put(ctx2, &flowData)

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

// Close closes read/write operation and commit the transaction.
func (s *GpssServer) Close(ctx context.Context, request *api.CloseRequest) (*api.TransferStats, error) {
	var err, taskErr error
	if err = s.helper.CheckCloseRequest(request); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	gpss.Glogger.Debugf("session:%s start to close", request.Session.ID)
	task := session.task
	if request.Abort {
		task.AbortQuery()
	}
	// Do not return if the taskErr is not nil since we may have some other cleanings to do.
	taskErr = task.Close()
	if taskErr != nil {
		gpss.Glogger.Errorf("Failed to close task for session '%s'\n%v", request.Session.ID, err)
	}

	engine := task.loadEngine
	if engine == nil {
		return nil, status.Error(codes.Internal, "Failed to get load engine when close the gpss server.")
	}
	extTable, err := engine.GetEngineUniqueID()
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	sessionKey := fmt.Sprintf("/%s/%s", s.GpssPrefix, extTable)
	s.gpfdistServer.SessionDetach(sessionKey)

	stats := &api.TransferStats{}

	if !task.QueryAborted() && request.MaxErrorRows != 0 {
		errorLogSQL := engine.GetErrorLogSQL(task.operationStartTime, task.operationEndTime)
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

	// The error count has to be queried before the external table gets dropped.
	stats.ErrorCount, err = engine.GetRejected(task.operationStartTime, task.operationEndTime)
	if err != nil {
		return nil, status.Error(codes.Internal, "Fail to get error count")
	}

	if !s.config.ReuseTables() {
		gpss.Glogger.Debugf("session:%s drop external table '%s'", request.Session.ID, extTable)
		err = dropExternalTable(extTable, session.conn)
		if err != nil {
			gpss.Glogger.Errorf("Failed to drop external table '%s'\n%v", extTable, err)
		}
	}

	// if error on task.close()
	if taskErr != nil {
		var errMsg = bytes.Buffer{}
		errMsg.WriteString(taskErr.Error())
		for _, msg := range stats.ErrorRows {
			errMsg.WriteString("\nError row: ")
			errMsg.WriteString(msg)
		}
		return nil, status.Error(codes.Internal, errMsg.String())
	}

	if stats.ErrorCount > 0 && s.config.ReuseTables() {
		sql := engine.GetErrorLogSQL(task.operationStartTime, task.operationEndTime)
		gpss.Glogger.Errorf("Please use following query to access the detailed error:\n%s", sql)
	}
	stats.SuccessCount = task.dataCount - stats.ErrorCount

	gpss.Glogger.Debugf("session:%s closed", request.Session.ID)
	return stats, nil
}

// dropExternalTable drops an external table
func dropExternalTable(quotedExtTable string, conn db.GPDBConnection) (err error) {
	extTableQuery := fmt.Sprintf(`DROP EXTERNAL TABLE IF EXISTS %s`, quotedExtTable)
	_, err = conn.Exec(extTableQuery)
	err = util.ErrWrapf(err, "failed to drop external table: %s", quotedExtTable)
	return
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

	gpss.Glogger.Infof("session:%s start to list schema", request.Session.ID)
	dbschemas, err := session.conn.ListSchema()
	if err != nil {
		gpss.Glogger.Errorf("session:%s list schema error:%v", request.Session.ID, err)
		return nil, status.Error(codes.Internal, err.Error())
	}
	schemas := api.Schemas{}
	for _, dbschema := range dbschemas {
		schema := api.Schema{Name: dbschema.Name, Owner: dbschema.Owner}
		schemas.Schemas = append(schemas.Schemas, &schema)
	}
	gpss.Glogger.Infof("session:%s list schema finished", request.Session.ID)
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

	gpss.Glogger.Infof("session:%s start to list table", request.Session.ID)
	dbtables, err := session.conn.ListTable(request.Schema)
	if err != nil {
		gpss.Glogger.Errorf("session:%s list table error:%v", request.Session.ID, err)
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
	gpss.Glogger.Infof("session:%s list table finished", request.Session.ID)
	return &tables, nil
}

// DescribeTable describes table metadata(column name and column type)
func (s *GpssServer) DescribeTable(ctx context.Context, request *api.DescribeTableRequest) (*api.Columns, error) {
	err := s.helper.CheckDescribeTableRequest(request)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	session, ok := s.manager.GetSession(request.Session.ID)
	if !ok {
		return nil, status.Error(codes.Internal, fmt.Sprintf("session not exists: %s", request.Session.ID))
	}

	gpss.Glogger.Infof("session:%s start to describe table", request.Session.ID)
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
		gpss.Glogger.Errorf("session:%s describe table error:%v", request.Session.ID, err)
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
	gpss.Glogger.Infof("session:%s describe table finished", request.Session.ID)
	return &columns, nil
}

// Check always retrun SERVING status for health check
func (s *GpssServer) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	return &healthpb.HealthCheckResponse{
		Status: healthpb.HealthCheckResponse_SERVING,
	}, nil
}

func (s *GpssServer) tearDown(peerAddr string) error {
	if pInfo, found := s.peers.Load(peerAddr); found {
		info := pInfo.(*peerInfo)
		for _, sessionID := range info.sessionIDs {
			if sess, ok := s.manager.GetSession(sessionID); ok {
				gpss.Glogger.Infof("force close session %s", sessionID)
				sess.task.AbortQuery()
				// ignore the error return here
				sess.task.Close()
				_ = s.manager.DelSession(sessionID)
			}
		}
		s.peers.Delete(peerAddr)
	}
	return nil
}

// Watch return SERVING status by default, and call teardown if client exits ungracefully
func (s *GpssServer) Watch(req *healthpb.HealthCheckRequest, stream healthpb.Health_WatchServer) error {
	var peerAddr string
	if peer, ok := peer.FromContext(stream.Context()); ok {
		peerAddr = peer.Addr.String()
		s.peers.Store(peerAddr, &peerInfo{
			sessionIDs:         make([]string, 0),
			healthCheckEnabled: true,
		})
	}
	gpss.Glogger.Debugf("watch health status for service: %s, peerAddr: %s", req.Service, peerAddr)
	update := make(chan healthpb.HealthCheckResponse_ServingStatus, 1)
	update <- healthpb.HealthCheckResponse_SERVING
	for {
		select {
		case servingStatus := <-update:
			gpss.Glogger.Debugf("send service status: %v", servingStatus)
			err := stream.Send(&healthpb.HealthCheckResponse{Status: servingStatus})
			if err != nil {
				return status.Error(codes.Canceled, "Stream has ended.")
			}
		case <-stream.Context().Done():
			if peerAddr != "" {
				err := s.tearDown(peerAddr)
				if err != nil {
					return status.Error(codes.Canceled, fmt.Sprintf("tearDown error: %v", err))
				}
			}
			return status.Error(codes.Canceled, "Session has ended.")
		}
		time.Sleep(time.Second)
	}
}

func ExecuteCredentialCheck(config *common.Config, ctx context.Context, intelligencer gpss.IntelligenceService) (err error) {
	meta, ok := metadata.FromIncomingContext(ctx)
	var (
		cliUsername string
		cliPassword string
	)
	if ok {
		if val, ok := meta["username"]; ok {
			cliUsername = val[0]
		}
		if val, ok := meta["password"]; ok {
			cliPassword = val[0]
		}
		return CredentialCheck(config, ctx, intelligencer, cliUsername, cliPassword)
	} else {
		return status.Error(codes.Unauthenticated, "Getting authentication info from client failed.")
	}
}

func CredentialCheck(config *common.Config, ctx context.Context, intelligencer gpss.IntelligenceService, cliUsername string, cliPassword string) error {
	if cliUsername == "" || cliPassword == "" {
		return status.Error(codes.Unauthenticated, "Authentication not set from client")
	}
	serverPass := strings.TrimPrefix(config.Auth.Password, "SHADOW:")
	shadowKey := config.GetShadowKey()
	kt := gpss.NewKeyText(shadowKey, serverPass)
	dePassword, err := intelligencer.Decrypt(ctx, kt)
	if nil != err {
		return err
	}
	if cliUsername != config.Auth.Username || dePassword != cliPassword {
		return status.Error(codes.Unauthenticated, "Wrong authentication info")
	}
	return nil
}

func init() {
	serverFPool = format.NewFPool()
}
