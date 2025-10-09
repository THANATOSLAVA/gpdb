package fileload

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"

	"google.golang.org/grpc"

	"github.com/pkg/errors"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/pivotal/gp-stream-server/utils/flow"
)

const gpfilePrefix = "gpfileload"

var _ gpss.Job = (*FileJob)(nil)

// errors
var (
	errEmptyConfig = errors.New("empty job config")
)

// FileJob loads data from local files.
type FileJob struct {
	services.JobLogger

	info              *gpss.JobInfo
	config            *fileconfig.ForeignSourceJobConfig
	loadengine        engine.LoadEngine
	dbconn            db.GPDBConnection
	reader            *FileReader
	gpfdistServer     gpfdist.Server
	serverConfig      *common.Config
	mu                *sync.Mutex
	flow              *flow.ChannelFlow
	totalAffectedRows int64
	totalRejectedRows int64
}

// JobOptions is the options of a FileJob
type JobOptions struct {
	Config        *fileconfig.ForeignSourceJobConfig
	ServerConfig  *common.Config
	GpfdistServer gpfdist.Server

	// job info
	Id   string
	Name string
	Yaml []byte
}

// NewJob constructs a FileJob object.
func NewJob(options *JobOptions) (fj *FileJob, err error) {
	if nil == options || nil == options.Config {
		return nil, errEmptyConfig
	}
	info := newJobInfo(options)
	fj = &FileJob{
		info:              info,
		config:            options.Config,
		gpfdistServer:     options.GpfdistServer,
		serverConfig:      options.ServerConfig,
		mu:                &sync.Mutex{},
		totalAffectedRows: gpss.UnknownRows,
		totalRejectedRows: gpss.UnknownRows,
	}
	return
}

// GetInfo returns file job info
func (fj *FileJob) GetInfo() gpss.JobInfo {
	return *fj.info
}

func (fj *FileJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: fj.totalAffectedRows,
		TotalRejectedRows: fj.totalRejectedRows,
	}
}

// Prepare returns error as early as possible before job is doing real work.
// It setups db engine and file reader, job is then ready to start.
func (fj *FileJob) Prepare(ctx context.Context, _ interface{}) (err error) {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	defer func() {
		if nil == err {
			return
		}
		// only print final status when err is not nil in Prepare(),
		// because if err is nil, final status is printed in Do()
		fj.printFinalStatus(err)
		err = util.ErrWrap(err, "File job failed to prepare")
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
	useMeta := config.Input.Meta != nil
	if useMeta {
		jobFormat, err = format.NewMultiFormatContainer(nil, config.Input.Content, config.Input.Meta, nil)
	} else {
		if _, ok := config.Input.Content.(*shared.CustomSourceDataFormat); ok {
			jobFormat, err = format.NewMultiFormatContainerFromSingleSource(nil, config.Input.Content)
		} else {
			jobFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
		}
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
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: fj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: fj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpfilePrefix,
			JobKey:         config.GetConfigKey(),
			ServerID:       fj.serverConfig.GetServerID(),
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
	flow := flow.NewChannel()
	flow.Open()
	uid, err := loadengine.GetEngineUniqueID()
	if err != nil {
		return
	}

	// attach read session to serve segment gpfdist read requests
	sessionKey := fmt.Sprintf("/%s/%s", gpfilePrefix, uid)
	session := gpfdist.NewReadSession(sessionKey)
	session.SetLogger(fj)
	session.SetInput(flow)
	fj.gpfdistServer.SessionAttach(session)

	filename := config.Source.GetFilePath()
	command, workdir := config.Source.GetCmd()
	var matches []string
	isFile := true
	if filename != "" {
		matches, err = filepath.Glob(filename)
	} else {
		matches = append(matches, command)
		isFile = false
	}

	if err != nil {
		return
	}
	numFiles := len(matches)
	if numFiles == 0 {
		return errors.Errorf("File not found: %s", filename)
	}
	name := fj.getName()
	fj.Debugf("Job %s created to load %v files", name, numFiles)
	fj.reader = NewFileReader(name, matches, jobFormat, flow, useMeta, workdir, isFile)
	fj.reader.SetLogger(fj)
	fj.reader.stderrAsFail = config.Source.EXEC.StderrAsFail
	return
}

// Do will do the real work until job is stopped or an error is encountered.
// It's a blocking function, returning means the job is finished.
func (fj *FileJob) Do(ctx context.Context) (err error) {
	// bind logger to current context
	ctx = fj.NewContextWithLogger(ctx)

	var startTime, endTime string
	var rejected int64
	var isCtxDone bool
	var pre_sql, td_sql string
	if nil != fj.config {
		pre_sql = fj.config.Task.PrepareSQL
		td_sql = fj.config.Task.TeardownSQL
	}
	prepareTeardownTask := db.NewPrepareTeardownTask(pre_sql, td_sql, fj.dbconn)

	defer func() {
		if err == nil {
			if isCtxDone {
				err = gpss.ErrStoppedByUser
			}
		} else {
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
	fj.reader.Start(ctx) // if ctx is done, should return as soon as possible.
	go func() {
		<-ctx.Done()
		fj.mu.Lock()
		defer fj.mu.Unlock()
		fj.reader.Close()
		isCtxDone = true
	}()
	fj.Debugf("engine execution start")
	var exeResult map[string]int64
	exeResult, err = fj.loadengine.Execute()
	if err != nil {
		fj.Debugf("load engine execute failed")
		return
	}
	fj.Debugf("engine get time start")
	endTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}

	if fj.reader.result != nil {
		// encounter some error while reading or executing file
		// we should break and rollback
		err = fj.reader.result
		return
	}

	fj.Debugf("engine commit start")
	err = fj.loadengine.Commit()
	if err != nil {
		return
	}

	fj.Debugf("engine get reject start")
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
	sche := options.Config.Schedule
	al := options.Config.Alert
	info = &gpss.JobInfo{
		Type:                    gpss.JobTypeForeignSourceFile,
		Name:                    name,
		ID:                      id,
		Yaml:                    options.Yaml,
		MaxRetries:              sche.MaxRetries,
		RetryInterval:           sche.GetRetryInterval(),
		RunningDuration:         sche.GetRunningDuration(),
		AutoStopRestartInterval: sche.GetAutoStopRestartInterval(),
		MaxRestartTimes:         sche.GetMaxRestartTimes(),
		QuitAtEOFAfter:          sche.GetQuitAtEOFAfter(),
		Command:                 al.GetAlertCommand(),
		Workdir:                 al.GetAlertWorkdir(),
		Timeout:                 al.GetAlertTimeout(),
	}
	return
}

func (fj *FileJob) getName() string {
	return fj.info.Name
}

func (fj *FileJob) getID() string {
	return fj.info.ID
}

// clean resourses and log
func (fj *FileJob) clean() {
	var err error
	// If there is error during clean, log and continue.
	// Clean as mush as possible.
	if nil != fj.reader {
		fj.reader.Close()
		//fj.reader = nil
	}
	if nil != fj.loadengine {
		err = fj.loadengine.Clean()
		//fj.loadengine = nil
		fj.logIfError(err, "File job failed to clean engine")
	}
	if nil != fj.dbconn {
		err = fj.dbconn.Close()
		//fj.dbconn = nil
		fj.logIfError(err, "File job failed to clean db connection")
	}
	fj.CloseLogger()
}

func (fj *FileJob) logIfError(err error, msg string) {
	if nil == err {
		return
	}
	fj.Debugf(msg+", reason: %v", err)
}

// PBInfo returns proto JobInfo.
func (fj *FileJob) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "FileJob GetPBInfo failed") }()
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

func (fj *FileJob) dryRunPrepare(ctx context.Context, opt interface{}) (err error) {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	config := fj.config
	var jobFormat format.Container
	useMeta := config.Input.Meta != nil
	if useMeta {
		jobFormat, err = format.NewMultiFormatContainer(nil, config.Input.Content, config.Input.Meta, nil)
	} else {
		if _, ok := config.Input.Content.(*shared.CustomSourceDataFormat); ok {
			jobFormat, err = format.NewMultiFormatContainerFromSingleSource(nil, config.Input.Content)
		} else {
			jobFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
		}
	}
	if err != nil {
		return
	}
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: fj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: fj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpfilePrefix,
			JobKey:         config.GetConfigKey(),
			ServerID:       fj.serverConfig.GetServerID(),
			JobInfo:        fj,
		},
		Reuse: fj.serverConfig.ReuseTables(),
	}
	loadengine := ext.NewExternalTableEngine(fj.dbconn, engineConfig)
	loadengine.SetLogger(fj)
	err = loadengine.Init(config, jobFormat)
	if err != nil {
		return
	}
	fj.loadengine = loadengine

	flow := flow.NewChannel()
	flow.Open()
	fj.flow = flow

	filename := config.Source.GetFilePath()
	command, workdir := config.Source.GetCmd()
	var matches []string
	isFile := true
	if filename != "" {
		matches, err = filepath.Glob(filename)
	} else {
		matches = append(matches, command)
		isFile = false
	}

	if err != nil {
		return
	}
	numFiles := len(matches)
	if numFiles == 0 {
		return errors.Errorf("File not found: %s", filename)
	}
	name := fj.getName()
	fj.Infof("Job %s created to load %v files", name, numFiles)
	fj.reader = NewFileReader(name, matches, jobFormat, fj.flow, useMeta, workdir, isFile)
	fj.reader.SetLogger(fj)
	return
}

func (fj *FileJob) dryRunDo(ctx context.Context) (err error) {
	var startTime, endTime string
	var rejected int64
	startTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	fj.reader.Start(ctx) // if ctx is done, should return as soon as possible.
	go func() {
		<-ctx.Done()
		fj.mu.Lock()
		defer fj.mu.Unlock()
		fj.reader.Close()
	}()
	fj.Debugf("dryRunDo engine execution start")
	var exeResult map[string]int64
	exeResult, err = fj.loadengine.Execute()
	if err != nil {
		return
	}
	fj.Debugf("dryRunDo engine get time start")
	endTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	fj.Debugf("dryRunDo engine get reject start")
	rejected, err = fj.loadengine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	for _, inserted := range exeResult {
		fj.Infof("Job %s finished, inserted %v, rejected %v", fj.getName(), inserted, rejected)
	}
	return nil
}

// DryRun mocks FileJob's Do function.
// 1. Create and connect a PseudoDB.
// 2. DryRunPrepare to prepare loadengine, flowchannel and filereader.
// 3. DryRunDo to start execution in loadengine.
// 4. Fet dryrun response.
// 5. close all related resource.
func (fj *FileJob) DryRun(req interface{}, stream grpc.ServerStream) (err error) {
	pdb := db.NewPseudoConnection()
	fj.dbconn = pdb
	var ctx = stream.Context()
	internalDB, err := fj.openDBConn(context.Background())
	if err != nil {
		return
	}
	conn, ok := fj.dbconn.(*db.PseudoConnection)
	if ok {
		if err = conn.SetConnection(internalDB); err != nil {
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
	uid, err := fj.loadengine.GetEngineUniqueID()
	if err != nil {
		return
	}

	// attach read session to serve segment gpfdist read requests
	sessionKey := fmt.Sprintf("/%s/%s", gpfilePrefix, uid)
	session := gpfdist.NewReadSession(sessionKey)
	session.SetLogger(fj)
	session.SetInput(fj.flow)
	fj.gpfdistServer.SessionAttach(session)
	defer fj.gpfdistServer.SessionDetach(sessionKey)

	err1 := fj.dryRunDo(ctx)
	if err1 != nil {
		return err1
	}
	if "" != fj.config.Task.PrepareSQL {
		pdb.Append("prepare sql: %s", fj.config.Task.PrepareSQL)
	}
	if "" != fj.config.Task.TeardownSQL {
		pdb.Append("teardown sql: %s", fj.config.Task.TeardownSQL)
	}
	got := pdb.ToString()
	info := fj.GetInfo()
	desc := gpss.Description{
		JobID:   info.ID,
		JobName: info.Name,
		JobType: "FileJob",
		Result:  got,
	}
	description, err := desc.Yaml()
	if err != nil {
		return
	}
	resp := &api.DryrunResponse{Description: description}
	err = stream.SendMsg(resp)
	<-ctx.Done()
	return ctx.Err()
}

func (fj *FileJob) initLogger() (err error) {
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

func (fj *FileJob) addTotalAffectedRows(rows int64) {
	if fj.totalAffectedRows == gpss.UnknownRows {
		fj.totalAffectedRows = rows
	} else {
		fj.totalAffectedRows += rows
	}
}

func (fj *FileJob) addTotalRejectedRows(rows int64) {
	if fj.totalRejectedRows == gpss.UnknownRows {
		fj.totalRejectedRows = rows
	} else {
		fj.totalRejectedRows += rows
	}
}

func (fj *FileJob) openDBConn(ctx context.Context) (db.GPDBConnection, error) {
	config := fj.config
	dsn := db.NewDataSourceName(config.DBConnection.Database, config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port, fj.getName())
	databaseClientCerts := fj.serverConfig.GetDatabaseClientSSLConfig()
	if databaseClientCerts != nil {
		dsn.CustomSSLCerts(databaseClientCerts.CertFile, databaseClientCerts.KeyFile, databaseClientCerts.CAFile)
	}
	return db.OpenDBConn(ctx, dsn)
}

func (fj *FileJob) printFinalStatus(err error) {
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
