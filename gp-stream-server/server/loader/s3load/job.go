package s3load

import (
	"context"
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/services"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"google.golang.org/grpc"
)

const gps3Prefix = "s3"

var _ gpss.Job = (*S3Job)(nil)

// errors
var (
	errEmptyConfig = errors.New("empty job config")
)

// S3Job loads data from S3 server.
type S3Job struct {
	services.JobLogger

	info              *gpss.JobInfo
	config            *s3config.Config
	loadengine        engine.LoadEngine
	dbconn            db.GPDBConnection
	serverConfig      *common.Config
	gpfdistServer     gpfdist.Server
	mu                *sync.Mutex
	urlPrefix         string
	totalAffectedRows int64
	totalRejectedRows int64
}

// JobOptions is the options of a S3Job
type JobOptions struct {
	Config        *s3config.Config
	ServerConfig  *common.Config
	GpfdistServer gpfdist.Server
	// job info
	Id   string
	Name string
	Yaml []byte
}

// NewJob contructs a S3Job object.
func NewJob(options *JobOptions) (fj *S3Job, err error) {
	if nil == options || nil == options.Config {
		return nil, errEmptyConfig
	}
	info := newJobInfo(options)
	fj = &S3Job{
		info:              info,
		config:            options.Config,
		serverConfig:      options.ServerConfig,
		gpfdistServer:     options.GpfdistServer,
		mu:                &sync.Mutex{},
		totalAffectedRows: gpss.UnknownRows,
		totalRejectedRows: gpss.UnknownRows,
	}
	return
}

// GetInfo returns S3 job info
func (fj *S3Job) GetInfo() gpss.JobInfo {
	return *fj.info
}

func (fj *S3Job) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: fj.totalAffectedRows,
		TotalRejectedRows: fj.totalRejectedRows,
	}
}

func (fj *S3Job) checkS3Protocol() (err error) {
	conn := fj.dbconn

	s3Funcs := []string{"read_from_s3", "write_to_s3"}
	for _, s3Func := range s3Funcs {
		sqlFuncCheck := fmt.Sprintf(
			"SELECT EXISTS(SELECT * FROM pg_proc WHERE proname = '%s');", s3Func)
		res := make([]bool, 0)
		err = conn.Select(&res, sqlFuncCheck)
		if err != nil {
			return
		}
		if !res[0] {
			return errors.Errorf("s3 function %s does not exist!", s3Func)
		}
	}

	sqlProtolCheck := "SELECT EXISTS(SELECT * FROM pg_extprotocol WHERE ptcname = 's3');"
	res := make([]bool, 0)
	err = conn.Select(&res, sqlProtolCheck)
	if err != nil {
		return
	}
	if !res[0] {
		return errors.Errorf("s3 protocol does not exist!")
	}
	return
}

// Prepare returns error as early as possible before job is doing real work.
// It setups db engine, job is then ready to start.
func (fj *S3Job) Prepare(ctx context.Context, opt interface{}) (err error) {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	defer func() {
		if nil == err {
			return
		}
		// only print final status when err is not nil in Prepare(),
		// because if err is nil, final status is printed in Do()
		fj.printFinalStatus(err)
		err = util.ErrWrap(err, "S3 job failed to prepare")
		fj.Errorf("err exec job prepare, %+v", err)
		fj.clean() // Init failed, clean resources.
	}()

	if err = fj.initLogger(); err != nil {
		return
	}

	fj.Infof("start job, id:%s, name:%s", fj.info.ID, fj.info.Name)
	fj.Debugf("job yml:\n%s", util.MaskSensitiveFields(string(fj.info.Yaml)))

	// bind logger to current context
	ctx = fj.NewContextWithLogger(ctx)

	config := fj.config
	var jobFormat format.Container

	if _, ok := config.Input.Content.(*shared.CustomSourceDataFormat); ok {
		jobFormat, err = format.NewMultiFormatContainerFromSingleSource(nil, config.Input.Content)
	} else {
		jobFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
	}

	if err != nil {
		return
	}

	conn, err := fj.openDBConn(ctx)
	if err != nil {
		return
	}
	if err = db.IsDoingRecover(conn); err != nil {
		return
	}
	fj.dbconn = conn
	if err = fj.dbconn.CreateExtensions(); nil != err {
		return
	}
	if err = fj.checkS3Protocol(); nil != err {
		return
	}
	url := config.Source.GetS3Path()
	schema := "http"
	if fj.serverConfig.GpfdistUseSSL() {
		schema = "https"
	}
	if fj.config.Source.S3Param != nil {
		url += fmt.Sprintf(" config_server=%s://%s/%s", schema, fj.serverConfig.GpfdistAddress(), gpfdist.S3_URL_Prefix)
	}
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: fj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: fj.serverConfig.GpfdistUseSSL(),
			Prefix:         gps3Prefix,
			JobKey:         config.GetConfigKey(),
			ServerID:       fj.serverConfig.GetServerID(),
			S3URL:          url,
			JobInfo:        fj,
		},
		Reuse: fj.serverConfig.ReuseTables(),
	}
	loadengine := ext.NewExternalTableEngine(conn, engineConfig)
	loadengine.SetLogger(fj)
	err = loadengine.Init(config, jobFormat)
	if err != nil {
		return
	}
	// TODO: do not do the explain check if skip-explain is set
	err = loadengine.Check()
	if err != nil {
		return
	}
	fj.loadengine = loadengine
	name := fj.getName()
	fj.Debugf("Job %s created to load from %v", name, config.Source.GetS3Path())

	// Add "S3Parameters/uid path and content to gpfdist server "
	uid, err := fj.loadengine.GetEngineUniqueID()
	if err != nil {
		return
	}
	fj.urlPrefix = fmt.Sprintf("/%s%s", gpfdist.S3_URL_Prefix, uid)
	content := fj.config.Source.S3Param.Format2Ini()

	// attach read session to serve segment gpfdist read requests
	session := gpfdist.NewReadSession(fj.urlPrefix)
	session.SetLogger(fj)
	session.SetInput(content)
	fj.gpfdistServer.SessionAttach(session)
	return
}

// Do will do the real work until job is stopped or an error is encountered.
// It's a blocking function, returning means the job is finished.
func (fj *S3Job) Do(ctx context.Context) (err error) {
	// bind logger to current context
	ctx = fj.NewContextWithLogger(ctx)

	var startTime, endTime string
	var rejected int64
	var isCtxDone bool
	var pre_sql, td_sql string
	if nil != fj.config {
		pre_sql = fj.config.Task.PrepareStatement
		td_sql = fj.config.Task.TeardownStatement
	}

	prepareTeardownTask := db.NewPrepareTeardownTask(pre_sql, td_sql, fj.dbconn)
	defer func() {
		if isCtxDone {
			err = gpss.ErrStoppedByUser
		}
		if err != nil {
			cliErrMsg := err.Error()
			if e := fj.loadengine.Rollback(); e != nil {
				fj.Debugf("LoadEngine Rollback failed. %v+", e)
			}
			// Following SQL is only valid if error is data error.
			sql := fj.loadengine.GetErrorLogSQL(startTime, "")
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			fj.Errorf("Job: %v failed: %s", fj.getName(), cliErrMsg)
		}

		taskErr := prepareTeardownTask.ExecuteTask(ctx, db.TEARDOWN_TASK)
		if taskErr != nil {
			err = taskErr
		}
		fj.printFinalStatus(err)
		fj.mu.Lock()
		defer fj.mu.Unlock()
		fj.clean()
	}()
	go func() {
		<-ctx.Done()
		fj.mu.Lock()
		defer fj.mu.Unlock()
		isCtxDone = true
	}()
	if fj.dbconn.SetContext(ctx) != nil {
		return
	}

	err = prepareTeardownTask.ExecuteTask(ctx, db.PREPARE_TASK)
	if err != nil {
		return
	}
	err = fj.loadengine.Begin()
	if err != nil {
		return
	}
	startTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	var exeResult map[string]int64
	exeResult, err = fj.loadengine.Execute()
	if err != nil {
		return
	}
	endTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	err = fj.loadengine.Commit()
	if err != nil {
		return
	}
	rejected, err = fj.loadengine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	fj.addTotalRejectedRows(rejected)
	for _, inserted := range exeResult {
		fj.Infof("Job %s finished, inserted %v, rejected %v", fj.getName(), inserted, rejected)
		fj.addTotalAffectedRows(inserted)
	}
	return nil
}

func (fj *S3Job) printFinalStatus(err error) {
	if err == nil {
		fj.Infof("job finished, id: %s, name: %s, status: %s, message: %s",
			fj.info.ID, fj.info.Name, gpss.JobStatusSuccess, gpss.StatusMsgSuccess)
	} else {
		if err == gpss.ErrStoppedByUser {
			fj.Infof("job finished, id: %s, name: %s, status: %s, message: %v",
				fj.info.ID, fj.info.Name, gpss.JobStatusStopped, err)
		} else {
			fj.Errorf("job finished, id: %s, name: %s, status: %s, message: %v",
				fj.info.ID, fj.info.Name, gpss.JobStatusError, err)
		}
	}
}

func newJobInfo(options *JobOptions) (info *gpss.JobInfo) {
	// set name and id
	var (
		id   = options.Id
		name = options.Name
	)
	if id == "" {
		id = options.Config.GetConfigKey()
	}
	if name == "" {
		name = id
	}
	al := options.Config.Alert
	info = &gpss.JobInfo{
		Type:          gpss.JobTypeForeignSourceS3,
		Name:          name,
		ID:            id,
		Yaml:          options.Yaml,
		MaxRetries:    0,
		RetryInterval: 0, /* S3 job don't need to retry */
		Command:       al.GetAlertCommand(),
		Workdir:       al.GetAlertWorkdir(),
		Timeout:       al.GetAlertTimeout(),
	}
	return
}

func (fj *S3Job) getName() string {
	return fj.info.Name
}

func (fj *S3Job) getID() string {
	return fj.info.ID
}

// clean resources and log
func (fj *S3Job) clean() {
	var err error
	if fj.urlPrefix != "" {
		fj.gpfdistServer.SessionDetach(fj.urlPrefix)
	}
	// If there is error during clean, log and continue.
	// Clean as mush as possible.
	if nil != fj.loadengine {
		err = fj.loadengine.Clean()
		fj.logIfError(err, "S3 job failed to clean engine")
	}
	if nil != fj.dbconn {
		err = fj.dbconn.Close()
		fj.logIfError(err, "S3 job failed to clean db connection")
	}
	fj.CloseLogger()
}

func (fj *S3Job) logIfError(err error, msg string) {
	if nil == err {
		return
	}
	fj.Debugf(msg+", reason: %v", err)
}

// PBInfo returns proto JobInfo.
func (fj *S3Job) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "S3Job GetPBInfo failed") }()
	v3, err := parse.OmniParseToV3(fj.GetInfo().Yaml)
	if nil != err {
		return nil, err
	}
	v3.ClearGreenplumPassword()
	yaml, err := v3.Yaml()
	if err != nil {
		return nil, err
	}
	return &api.JobInfo{
		Id:                fj.getID(),
		Name:              fj.getName(),
		YamlContent:       string(yaml),
		TotalAffectedRows: fj.totalAffectedRows,
		TotalRejectedRows: fj.totalRejectedRows,
	}, nil
}
func (fj *S3Job) dryRunPrepare(ctx context.Context, opt interface{}) (err error) {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	defer func() {
		if nil == err {
			return
		}
		err = util.ErrWrap(err, "S3 job failed to prepare")
		fj.clean() // Init failed, clean resources.
	}()
	config := fj.config
	conn := fj.dbconn

	var jobFormat format.Container

	if _, ok := config.Input.Content.(*shared.CustomSourceDataFormat); ok {
		jobFormat, err = format.NewMultiFormatContainerFromSingleSource(nil, config.Input.Content)
	} else {
		jobFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
	}

	if err != nil {
		return
	}

	if err = db.IsDoingRecover(conn); err != nil {
		return
	}
	if err = fj.dbconn.CreateExtensions(); nil != err {
		return
	}
	if err = fj.checkS3Protocol(); nil != err {
		return
	}
	url := config.Source.GetS3Path()
	schema := "http"
	if fj.serverConfig.GpfdistUseSSL() {
		schema = "https"
	}
	if fj.config.Source.S3Param != nil {
		url += fmt.Sprintf(" config_server=%s://%s/%s", schema, fj.serverConfig.GpfdistAddress(), gpfdist.S3_URL_Prefix)
	}
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: fj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: fj.serverConfig.GpfdistUseSSL(),
			Prefix:         gps3Prefix,
			JobKey:         config.GetConfigKey(),
			ServerID:       fj.serverConfig.GetServerID(),
			S3URL:          url,
			JobInfo:        fj,
		},
		Reuse: fj.serverConfig.ReuseTables(),
	}
	loadengine := ext.NewExternalTableEngine(conn, engineConfig)
	loadengine.SetLogger(fj)
	err = loadengine.Init(config, jobFormat)
	if err != nil {
		return
	}
	err = loadengine.Check()
	if err != nil {
		return
	}
	fj.loadengine = loadengine

	return
}
func (fj *S3Job) dryRunDo(ctx context.Context) (err error) {
	var startTime, endTime string
	var isCtxDone bool
	defer func() {
		if isCtxDone {
			err = gpss.ErrStoppedByUser
		}
		if err != nil {
			_ = fj.loadengine.Rollback()
		}
		fj.mu.Lock()
		defer fj.mu.Unlock()
		fj.clean()
	}()
	go func() {
		<-ctx.Done()
		fj.mu.Lock()
		defer fj.mu.Unlock()
		isCtxDone = true
	}()

	if fj.dbconn.SetContext(ctx) != nil {
		return
	}
	err = fj.loadengine.Begin()
	if err != nil {
		return
	}
	startTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	_, err = fj.loadengine.Execute()
	if err != nil {
		return
	}
	endTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	err = fj.loadengine.Commit()
	if err != nil {
		return
	}
	_, err = fj.loadengine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	return nil
}

// DryRun returns the recorded sql that S3 job will execute when job starts
func (fj *S3Job) DryRun(req interface{}, stream grpc.ServerStream) (err error) {
	pdb := db.NewPseudoConnection()
	fj.dbconn = pdb
	var ctx = stream.Context()

	internalDB, err := fj.openDBConn(ctx)
	if err != nil {
		return
	}

	conn, ok := fj.dbconn.(*db.PseudoConnection)
	if ok {
		if err := conn.SetConnection(internalDB); err != nil {
			return err
		}
		fj.dbconn = conn
	} else {
		return errors.New("not pass a db.PseudoDB for dry run")
	}

	err = fj.dryRunPrepare(ctx, nil)
	if err != nil {
		return err
	}
	err1 := fj.dryRunDo(ctx)
	if err1 != nil {
		return err1
	}
	var loadengine = fj.loadengine.(*ext.ExternalTableEngine)
	extTable := loadengine.GetExtTable()
	errorCheckQuery := fj.loadengine.GetErrorLogSQL("", "")
	pdb.Append("error sql query: %s", errorCheckQuery)
	pdb.Append("clean up error table: SELECT gp_truncate_error_log('%s')", extTable.QuotedTableName)

	if fj.config.Task.PrepareStatement != "" {
		pdb.Append("prepare sql: %s", fj.config.Task.PrepareStatement)
	}
	if fj.config.Task.TeardownStatement != "" {
		pdb.Append("teardown sql: %s", fj.config.Task.TeardownStatement)
	}

	got := pdb.ToString()
	info := fj.GetInfo()
	desc := gpss.Description{
		JobID:   info.ID,
		JobName: info.Name,
		JobType: "S3Job",
		Result:  got,
	}
	description, err := desc.Yaml()
	if err != nil {
		return
	}
	resp := &api.DryrunResponse{Description: description}
	err = stream.SendMsg(resp)
	return
}

func (fj *S3Job) initLogger() (err error) {
	splitLogByJob := fj.serverConfig.GetSplitLogByJob()
	defer fj.SetLoggerJobId(fj.info.ID)

	if splitLogByJob == "" {
		// use global logger
		fj.SetLogger(gpss.Glogger)
		return nil
	}
	// use split logger
	logName := fmt.Sprintf("gpss_%s", fj.info.Name)
	loggerOptions := &services.LoggerOption{
		ProgramName:   logName,
		Dir:           fj.serverConfig.GetLoggingDir(),
		BackendLevel:  fj.serverConfig.GetBackendLogLevel(),
		FrontendLevel: fj.serverConfig.GetFrontendLogLevel(),
	}
	split, err := services.NewJobLogger(loggerOptions)
	if err != nil {
		return err
	}
	fj.SetLogger(split)
	return nil
}

func (fj *S3Job) addTotalAffectedRows(rows int64) {
	if fj.totalAffectedRows == gpss.UnknownRows {
		fj.totalAffectedRows = rows
	} else {
		fj.totalAffectedRows += rows
	}
}

func (fj *S3Job) addTotalRejectedRows(rows int64) {
	if fj.totalRejectedRows == gpss.UnknownRows {
		fj.totalRejectedRows = rows
	} else {
		fj.totalRejectedRows += rows
	}
}

func (fj *S3Job) openDBConn(ctx context.Context) (db.GPDBConnection, error) {
	config := fj.config
	dsn := db.NewDataSourceName(config.DBConnection.Database, config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port, fj.getName())
	databaseClientCerts := fj.serverConfig.GetDatabaseClientSSLConfig()
	if databaseClientCerts != nil {
		dsn.CustomSSLCerts(databaseClientCerts.CertFile, databaseClientCerts.KeyFile, databaseClientCerts.CAFile)
	}
	return db.OpenDBConn(ctx, dsn)
}
