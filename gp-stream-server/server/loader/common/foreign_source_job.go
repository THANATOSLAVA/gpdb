package common

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc"
)

var _ gpss.Job = (*ForeignSourceGreenplumTargetJob)(nil)

type ForeignSourceJob interface {

	// GetDatabaseConnectionConfig returns config to establish a database connection
	GetDatabaseConnectionConfig() shared.GreenplumConnection

	// InitFormatContainer returns the format container of the job
	InitFormatContainer() (format.Container, error)

	// GetConfigKey returns config key of the job
	GetConfigKey() string

	// GetExternalTablePrefix returns the prefix used by the external table
	GetExternalTablePrefix() string

	// GetConfigCommonContainer returns the config which implements ConfigCommonContainer interface
	GetConfigCommonContainer() shared.ConfigCommonContainer

	// InitSourceReader creates the source reader and init it
	InitSourceReader(initOptions gpss.JobInitOptions, offsetHistoryStore OffsetHistoryStore) (SourceReader, error)

	// InitOffsetHistoryStore creates the history offset store
	InitOffsetHistoryStore(conn db.GPDBConnection) (OffsetHistoryStore, error)

	// GetBatchCommitOptions returns batch commit options, such as max rows and intervals
	GetBatchCommitOptions() shared.ConfigCommit

	// GetConsistency returns consistency,such as strong|at-least|at-most
	GetConsistency() string

	// GetPrepareTeardownTaskOptions returns options to create prepare sql and teardown sql task
	GetPrepareTeardownTaskOptions() shared.ConfigTask

	// SetJobLogger sets the job logger of the job
	SetJobLogger(logger gpss.Logger)

	// EstimateLoad returns the estimate load of the job
	EstimateLoad() (int, error)

	// GetReadBuffer returns the read buffer of the job
	GetReadBuffer() int
}

// ForeignSourceGreenplumTargetJob is a skeleton job which contains common logic of all different type jobs to import data
// from foreign sources to gpdb
// We use template pattern here, ForeignSourceGreenplumTargetJob extracts common logic from KafkaJob, but it's more abstract,
// Some specific behaviors for different type jobs are delegated to ForeignSourceGreenplumTargetJob.job for polymorphism
// We expect it to be reused in the future, not only just for rabbitMQ queue and stream job
type ForeignSourceGreenplumTargetJob struct {
	services.JobLogger
	mu                  *sync.Mutex
	info                *gpss.JobInfo
	initOptions         *gpss.JobInitOptions
	serverConfig        *common.Config
	connectionFactory   ConnectionFactory
	databaseConnection  db.GPDBConnection
	prepareTeardownTask *db.PrepareTeardownTask
	sourceReader        SourceReader
	loadEngine          engine.LoadEngine
	throttle            *flow.ThrottleImpl
	batch               *Batch
	session             *gpfdist.ReadSession
	batchOffsetRecorder *OffsetRecorder
	gpfdistServer       gpfdist.Server
	offsetHistoryStore  OffsetHistoryStore
	totalAffectedRows   int64
	totalRejectedRows   int64
	progress            *StreamProgress
	progressLogger      gpss.Logger // The logger for printing progress information

	foreignSourceJob ForeignSourceJob
}

func NewGPTargetJob(info *gpss.JobInfo, serverConfig *common.Config, gpfdistServer gpfdist.Server, foreignSourceJob ForeignSourceJob) *ForeignSourceGreenplumTargetJob {
	return &ForeignSourceGreenplumTargetJob{
		mu:                  &sync.Mutex{},
		info:                info,
		serverConfig:        serverConfig,
		connectionFactory:   &DefaultConnectionFactory{},
		gpfdistServer:       gpfdistServer,
		totalAffectedRows:   gpss.UnknownRows,
		totalRejectedRows:   gpss.UnknownRows,
		foreignSourceJob:    foreignSourceJob,
		batchOffsetRecorder: NewOffsetRecorder(),
	}
}

func (job *ForeignSourceGreenplumTargetJob) GetInfo() gpss.JobInfo {
	return *job.info
}

func (job *ForeignSourceGreenplumTargetJob) GetName() string {
	return job.info.Name
}

func (job *ForeignSourceGreenplumTargetJob) Prepare(ctx context.Context, p interface{}) (err error) {
	job.mu.Lock()
	defer func() {
		job.mu.Unlock()
		if err != nil {
			// only print final status when err is not nil in Prepare(),
			// because if err is nil, final status is printed in Do()
			job.printFinalStatus(err)
			err = util.ErrWrap(err, "job failed to prepare")
			job.Errorf("err exec job prepare, %+v", err)
			job.clean()
		}
	}()

	if err = job.initLogger(); err != nil {
		return
	}

	// bind logger to current context
	ctx = job.NewContextWithLogger(ctx)
	job.foreignSourceJob.SetJobLogger(job)

	job.Infof("start job, id: %s, name: %s", job.info.ID, job.info.Name)
	job.Debugf("job yml:\n%s", util.MaskSensitiveFields(string(job.info.Yaml)))

	// init options, such as: force-reset-offset, quit-at-eof
	if p == nil || reflect.ValueOf(p).IsNil() {
		job.initOptions = &gpss.JobInitOptions{}
	} else {
		job.initOptions = p.(*gpss.JobInitOptions)
	}

	// prepare and validate database connection, install extensions
	if err = job.initDatabaseConnection(ctx); err != nil {
		return
	}
	job.initPrepareTeardownTask()

	// init format container
	var formatContainer format.Container
	if formatContainer, err = job.foreignSourceJob.InitFormatContainer(); err != nil {
		return
	}

	// prepare load engine
	if err = job.initLoadEngine(formatContainer); err != nil {
		return
	}

	// init offset history store if needed
	if job.offsetHistoryStore, err = job.foreignSourceJob.InitOffsetHistoryStore(job.databaseConnection); err != nil {
		return
	} else {
		if err := job.offsetHistoryStore.Lock(); err != nil {
			return err
		}
	}

	// start to build the pipeline, data flows from upstream to downstream as below:
	// 		upstream --------------------------------------------------------------> downstream

	// pipeline:
	// 		source reader ----------> throttleFlow ----------> batchFlow ----------> gpfdist

	// pipeline with push/pull directions:
	// 		source reader --(push)--> throttleFlow <--(pull)-- batchFlow <--(pull)-- gpfdist
	throttleFlow := flow.NewThrottle(job.info.Name, job.foreignSourceJob.GetReadBuffer())
	throttleFlow.SetLogger(job)
	job.throttle = throttleFlow

	// init batchFlow and link throttleFlow -> batchFlow
	job.initBatchFlow(throttleFlow)

	// init source reader
	if job.sourceReader, err = job.foreignSourceJob.InitSourceReader(*job.initOptions, job.offsetHistoryStore); err != nil {
		return
	}
	// link source reader -> throttleFlow
	job.sourceReader.LinkDownstream(throttleFlow)

	if listener, ok := job.sourceReader.(BatchListener); ok {
		job.batch.AddListener(listener)
		job.batch.AddListener(job.batchOffsetRecorder)
	}

	//setup gpfdist
	var uid string
	if uid, err = job.loadEngine.GetEngineUniqueID(); err != nil {
		return
	}
	// link batchFlow -> gpfdist server
	// attach read session to serve segment gpfdist read requests
	var (
		sessionKey = fmt.Sprintf("/%s/%s", job.foreignSourceJob.GetExternalTablePrefix(), uid)
		session    = gpfdist.NewReadSession(sessionKey)
	)
	session.SetLogger(job)
	session.SetInput(job.batch)
	job.session = session
	job.gpfdistServer.SessionAttach(session)

	if err = job.initProgressLogger(); nil != err {
		return
	}

	job.progress = NewStreamProgress(job.batchOffsetRecorder, job.progressLogger)
	job.progress.SetLogger(job)
	return
}

func (job *ForeignSourceGreenplumTargetJob) Do(ctx context.Context) (err error) {
	ctx = job.NewContextWithLogger(ctx)
	var startTime, endTime string
	var isCtxDone = new(uint32)
	*isCtxDone = 0
	defer func() {
		if atomic.LoadUint32(isCtxDone) > 0 {
			err = gpss.ErrStoppedByUser
			_ = job.databaseConnection.SetContext(context.Background())
		} else if err != nil {
			cliErrMsg := err.Error()
			// Following SQL is only valid if error is data error.
			// The end time is not accurate for now. Limit results by the start time only.
			sql := job.loadEngine.GetErrorLogSQL(startTime, "")
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			job.Errorf("Job %s failed: %s", job.info.Name, cliErrMsg)
		}

		taskErr := job.prepareTeardownTask.ExecuteTask(ctx, db.TEARDOWN_TASK)
		if taskErr != nil {
			err = taskErr
		}

		job.printFinalStatus(err)

		job.mu.Lock()
		defer job.mu.Unlock()
		job.clean()
	}()
	if err = job.databaseConnection.SetContext(ctx); err != nil {
		return
	}
	if err = job.sourceReader.Start(ctx); err != nil {
		return
	}
	go func() {
		// if ctx is done, should return as soon as possible.
		<-ctx.Done()
		job.mu.Lock()
		defer job.mu.Unlock()
		atomic.StoreUint32(isCtxDone, 1)
	}()

	if startTime, err = job.databaseConnection.GetDBTime(); err != nil {
		return
	}
	if err = job.prepareTeardownTask.ExecuteTask(ctx, db.PREPARE_TASK); err != nil {
		return
	}

	batchNum := int64(0)
	batchTask := job.initBatchTask()

	var totalLoaded, batchResult map[string]int64
	totalLoaded = make(map[string]int64)

	var (
		throttleMetric = job.throttle.Metric()
		batchMetric    = job.batch.Metric()
		gpfdistMetric  = job.session.Metric()
		batchRecorder  = job.batchOffsetRecorder
	)
	for {
		//reset all metrics
		throttleMetric.Reset()
		batchMetric.Reset()
		gpfdistMetric.Reset()
		batchRecorder.Reset()
		if batchResult, err = job.doJobBatch(ctx, batchNum); err != nil {
			return
		}
		job.Debugf("[metrics] %s -> %s -> %s", throttleMetric, batchMetric, gpfdistMetric)
		for target, count := range batchResult {
			if totalCount, ok := totalLoaded[target]; ok {
				totalLoaded[target] = totalCount + count
			} else {
				totalLoaded[target] = count
			}
		}
		//batch task should be done in batch.go
		if err = batchTask.ExecuteTaskOnBatchInterval(ctx, batchNum); err != nil {
			return
		}
		batchNum++
		//If there are more data in the channel to process
		if job.batch.IsDrained() {
			job.Debugf("Data loading of job %s finished", job.info.Name)
			break
		}
	}

	if err = batchTask.ExecuteTask(ctx, batchNum-1); err != nil {
		return
	}

	if endTime, err = job.databaseConnection.GetDBTime(); err != nil {
		return
	}

	// TODO report progress
	var rejected int64
	if rejected, err = job.loadEngine.GetRejected(startTime, endTime); err != nil {
		job.Infof("total rejected:%d", rejected)
		return
	}

	for table, rowsInserted := range totalLoaded {
		job.Report(table, rowsInserted, rejected, job.progress)
	}
	// check if there's error during reader running
	if readerErr := job.sourceReader.Err(); readerErr != nil {
		err = readerErr
	}
	return
}

func (job *ForeignSourceGreenplumTargetJob) doJobBatch(ctx context.Context, batchNum int64) (exeResult map[string]int64, err error) {
	job.Debugf("Start batch %v", batchNum)
	batchCtx, cancel := context.WithCancel(ctx)
	job.progress.ResetHistoryRecord()
	ready := job.batch.Start(batchCtx)

	defer func() {
		cancel()
		reason := job.batch.Wait()
		job.Debugf("batch %v finished,reason:%v", batchNum, reason.String())
	}()

	_, ok := <-ready
	if !ok {
		// idle batch, return
		return
	}

	// reset engine executors by offset info
	if err = job.loadEngine.ResetExecs(nil); err != nil {
		return
	}
	//insert data and history into gpdb in one transaction
	if err = job.loadEngine.Begin(); err != nil {
		return
	}
	defer func() {
		if err != nil {
			job.Errorf("err exec job batch. %v+", err)
			// No way to handle error of Rollback.
			if e := job.loadEngine.Rollback(); e != nil {
				job.Errorf("rollback failed. %v+", e)
			}
			job.Debugf("rollback the batch %v due to %v", batchNum, err)
		}
	}()

	var startTime, endTime string

	//record start time
	if startTime, err = job.databaseConnection.GetDBTime(); err != nil {
		err = util.ErrWrap(err, "Failed to get batch start time from DB")
		return
	}

	if exeResult, err = job.loadEngine.Execute(); err != nil {
		recovered, ok := err.(*ext.LogicalErrorRedirected)
		if !ok {
			// Non-recoverable error
			err = util.ErrWrap(err, "Failed to execute batch")
			return
		}
		job.Warningf("Expression error encountered job %s batch %v: %v", job.info.Name, batchNum, recovered)
		// Expression error is successfully recovered, continue loading.
	}
	if endTime, err = job.databaseConnection.GetDBTime(); err != nil {
		err = util.ErrWrap(err, "Failed to get batch end time from DB")
		return
	}
	beginOffsets, endOffsets := job.batchOffsetRecorder.GetOffsets()
	if err = job.offsetHistoryStore.SaveOffset(beginOffsets, endOffsets, startTime, endTime); err != nil {
		return
	}

	consistency := job.foreignSourceJob.GetConsistency()
	if consistency == shared.ConsistencyAtMost {
		if err = job.sourceReader.Commit(); err != nil {
			err = util.ErrWrap(err, "Failed to save history before commit")
			return
		}
	}

	var rowsRejected int64
	rowsRejected, err = job.loadEngine.GetRejected(startTime, endTime)
	if err != nil {
		err = util.ErrWrap(err, "failed to get reject rows number")
		return
	}
	job.addTotalRejectedRows(rowsRejected)

	// commit transaction
	if err = job.loadEngine.Commit(); err != nil {
		return
	}

	if consistency == shared.ConsistencyAtLeast {
		if err = job.sourceReader.Commit(); err != nil {
			err = util.ErrWrap(err, "Failed to save history after commit")
			return
		}
	}

	// Record and report job progress
	transferred := job.progress.GetTransferred()
	for table, rowsInserted := range exeResult {
		job.Debugf("Batch result %v %v: transferred %v, inserted %v, rejected %v, table %v", job.GetName(),
			batchNum, transferred, rowsInserted, rowsRejected, table)
		job.addTotalAffectedRows(rowsInserted)
		progressMessage := NewProgressMessage(batchNum, startTime, endTime, transferred, rowsInserted, rowsRejected)
		if err = job.progress.RecordProgressForBatch(progressMessage); err != nil {
			return
		}
	}
	if err = job.emitBatchFinishedEvent(); err != nil {
		return
	}
	return
}

// emitBatchFinishedEvent emits an event when a batch is finished
func (job *ForeignSourceGreenplumTargetJob) emitBatchFinishedEvent() error {
	e := event.StatusEvent{
		JobName:           job.info.Name,
		JobID:             job.info.ID,
		From:              gpss.JobStatusRunning,
		To:                gpss.JobStatusRunning,
		Message:           "",
		JobYaml:           job.GetInfo().Yaml,
		TotalAffectedRows: job.totalAffectedRows,
		TotalRejectedRows: job.totalRejectedRows,
	}
	if err := event.EmitStatusEvent(e); nil != err {
		job.Warnf("emit event: %v failed: %v", e.Str(), err)
		return err
	}
	return nil
}

func (job *ForeignSourceGreenplumTargetJob) DryRun(req interface{}, stream grpc.ServerStream) error {
	return nil
}

func (job *ForeignSourceGreenplumTargetJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: job.totalAffectedRows,
		TotalRejectedRows: job.totalRejectedRows,
	}
}

func (job *ForeignSourceGreenplumTargetJob) clean() {
	if job.sourceReader != nil {
		job.sourceReader.Close()
	}
	// If there is error during clean, log and continue.
	// Clean as mush as possible.
	if job.loadEngine != nil {
		uid, err := job.loadEngine.GetEngineUniqueID()
		if err == nil {
			sessionKey := fmt.Sprintf("/%s/%s", job.foreignSourceJob.GetExternalTablePrefix(), uid)
			job.gpfdistServer.SessionDetach(sessionKey)
		} else {
			job.Errorf("error get load engine unique id when clean,error:%v", err)
		}

		if err = job.loadEngine.Clean(); err != nil {
			job.Errorf("job failed to clean engine, reason: %v", err)
		}
	}
	if job.databaseConnection != nil {
		if job.offsetHistoryStore != nil {
			if err := job.offsetHistoryStore.Unlock(); err != nil {
				job.Errorf("job failed to unlock offset history store, reason: %v", err)
			}
		}
		if err := job.databaseConnection.Close(); err != nil {
			job.Errorf("job failed to clean db connection, reason: %v", err)
		}
	}
	if job.progress != nil && job.progress.Running {
		job.progress.EndProgress()
	}
	job.CloseLogger()
}

func (job *ForeignSourceGreenplumTargetJob) addTotalAffectedRows(rows int64) {
	if job.totalAffectedRows == gpss.UnknownRows {
		job.totalAffectedRows = rows
	} else {
		job.totalAffectedRows += rows
	}
}

func (job *ForeignSourceGreenplumTargetJob) addTotalRejectedRows(rows int64) {
	if job.totalRejectedRows == gpss.UnknownRows {
		job.totalRejectedRows = rows
	} else {
		job.totalRejectedRows += rows
	}
}

func (job *ForeignSourceGreenplumTargetJob) initLogger() (err error) {
	splitLogByJob := job.serverConfig.GetSplitLogByJob()
	defer job.SetLoggerJobId(job.info.ID)
	if splitLogByJob == "" {
		// use global logger
		job.SetLogger(gpss.Glogger)
		return nil
	}
	// use split logger
	logName := fmt.Sprintf("gpss_%s", job.info.Name)
	loggerOptions := &services.LoggerOption{
		ProgramName:   logName,
		Dir:           job.serverConfig.GetLoggingDir(),
		BackendLevel:  job.serverConfig.GetBackendLogLevel(),
		FrontendLevel: job.serverConfig.GetFrontendLogLevel(),
	}
	split, err := services.NewJobLogger(loggerOptions)
	if err != nil {
		return err
	}
	job.SetLogger(split)
	return nil
}

// initDatabaseConnection
// 1.establish a database connection
// 2.check if database is doing recover
// 3.install extension to database
func (job *ForeignSourceGreenplumTargetJob) initDatabaseConnection(ctx context.Context) (err error) {
	config := job.foreignSourceJob.GetDatabaseConnectionConfig()
	dsn := db.NewDataSourceName(config.Database, config.User, config.Password, config.Host, config.Port, job.GetInfo().Name)
	databaseClientCerts := job.serverConfig.GetDatabaseClientSSLConfig()
	if databaseClientCerts != nil {
		dsn.CustomSSLCerts(databaseClientCerts.CertFile, databaseClientCerts.KeyFile, databaseClientCerts.CAFile)
	}
	if job.databaseConnection, err = job.connectionFactory.NewConnection(ctx, dsn); err != nil {
		return
	}

	// check if current database is doing recover
	if err = db.IsDoingRecover(job.databaseConnection); err != nil {
		return
	}

	// install extensions to current database
	if err = job.databaseConnection.CreateExtensions(); err != nil {
		return
	}
	return
}

func (job *ForeignSourceGreenplumTargetJob) initPrepareTeardownTask() {
	options := job.foreignSourceJob.GetPrepareTeardownTaskOptions()
	job.prepareTeardownTask = db.NewPrepareTeardownTask(options.PrepareSQL, options.TeardownSQL, job.databaseConnection)
}

func (job *ForeignSourceGreenplumTargetJob) initBatchTask() *BatchTask {
	options := job.foreignSourceJob.GetPrepareTeardownTaskOptions()
	return NewBatchTask(options.BatchSQL, int64(options.BatchInterval), job.databaseConnection)
}

// initLoadEngine create an external table engine and init executor
func (job *ForeignSourceGreenplumTargetJob) initLoadEngine(formatContainer format.Container) (err error) {
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: job.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: job.serverConfig.GpfdistUseSSL(),
			Prefix:         job.foreignSourceJob.GetExternalTablePrefix(),
			JobKey:         job.foreignSourceJob.GetConfigKey(),
			ServerID:       job.serverConfig.GetServerID(),
			JobInfo:        job,
		},
		Reuse:        job.serverConfig.ReuseTables(),
		MultiOutputs: len(job.foreignSourceJob.GetConfigCommonContainer().GetGreenplumOutputs()) > 1,
	}
	loadEngine := ext.NewExternalTableEngine(job.databaseConnection, engineConfig)
	loadEngine.SetLogger(job)
	if err = loadEngine.Init(job.foreignSourceJob.GetConfigCommonContainer(), formatContainer); err != nil {
		return
	}

	if !job.initOptions.SkipExplain {
		if err = loadEngine.Check(); err != nil {
			return
		}
	}
	job.loadEngine = loadEngine
	return
}

func (job *ForeignSourceGreenplumTargetJob) initBatchFlow(upstream flow.GetFlow) {
	commitOptions := job.foreignSourceJob.GetBatchCommitOptions()
	// init batch flow and link throttleFlow -> batch flow
	interval := time.Duration(commitOptions.Interval) * time.Millisecond
	job.batch = NewBatch(commitOptions.MaxRow, interval)
	job.batch.LinkUpstream(upstream)
}

func (job *ForeignSourceGreenplumTargetJob) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "ForeignSourceGreenplumTargetJob GetPBInfo failed") }()
	v3, err := parse.OmniParseToV3(job.GetInfo().Yaml)
	if nil != err {
		return nil, err
	}
	v3.ClearGreenplumPassword()
	yaml, err := v3.Yaml()
	if err != nil {
		return nil, err
	}
	return &api.JobInfo{
		Id:                job.info.ID,
		Name:              job.info.Name,
		YamlContent:       string(yaml),
		TotalAffectedRows: job.totalAffectedRows,
		TotalRejectedRows: job.totalRejectedRows,
	}, nil
}

func (job *ForeignSourceGreenplumTargetJob) EstimateLoad() (int, error) {
	return job.foreignSourceJob.EstimateLoad()
}

func (job *ForeignSourceGreenplumTargetJob) SetConnectionFactory(connectionFactory ConnectionFactory) {
	job.connectionFactory = connectionFactory
}

func (job *ForeignSourceGreenplumTargetJob) printFinalStatus(err error) {
	if err == nil {
		job.Infof("job finished, id: %s, name: %s, status: %s, message: %s",
			job.info.ID, job.info.Name, gpss.JobStatusSuccess, gpss.StatusMsgSuccess)
	} else {
		if err == gpss.ErrStoppedByUser {
			job.Infof("job finished, id: %s, name: %s, status: %s, message: %v",
				job.info.ID, job.info.Name, gpss.JobStatusStopped, err)
		} else {
			job.Errorf("job finished, id: %s, name: %s, status: %s, message: %v",
				job.info.ID, job.info.Name, gpss.JobStatusError, err)
		}
	}
}

func (job *ForeignSourceGreenplumTargetJob) Report(targetTable string, rowsInserted, rowsRejected int64, r KReporter) {
	job.Infof("Target table: %v", targetTable)
	job.Infof("Inserted %v rows", rowsInserted)
	job.Infof("Rejected %v rows", rowsRejected)
	r.Report()
}

func (job *ForeignSourceGreenplumTargetJob) Lock() {
	job.mu.Lock()
}

func (job *ForeignSourceGreenplumTargetJob) Unlock() {
	job.mu.Unlock()
}

// Subscribe will return a channel which will receive the progress message.
// The stream will be closed when context is done or the stream buffer is full.
// Each time calling the function will get an independent stream.
func (job *ForeignSourceGreenplumTargetJob) Subscribe(ctx context.Context) (stream <-chan *BatchProgress, err error) {
	if nil == job.progress {
		return nil, errors.New("job progress is nil")
	}
	stream, err = job.progress.Subscribe(ctx)
	return
}

// initProgressLogger inits the progress logger of job
func (job *ForeignSourceGreenplumTargetJob) initProgressLogger() error {
	var (
		logName = job.getProgressLogNameByJob()
		logDir  = job.serverConfig.GetLoggingDir()
		options = &services.LoggerOption{
			ProgramName: logName,
			Dir:         logDir,
		}
		progressLogger gpss.Logger
		err            error
	)
	if progressLogger, err = services.NewProgressLogger(options); err != nil {
		return err
	}
	job.progressLogger = progressLogger
	return nil
}

// getProgressLogNameByJob returns the progress log name
// progress_{jobName}_{jobId}
// the length of jobId is 8 characters at most
func (job *ForeignSourceGreenplumTargetJob) getProgressLogNameByJob() string {
	return ComposeProgressName(job.getName(), job.getID())
}

func (job *ForeignSourceGreenplumTargetJob) getName() string {
	return job.info.Name
}

func (job *ForeignSourceGreenplumTargetJob) getID() string {
	return job.info.ID
}

// Only for test
func (job *ForeignSourceGreenplumTargetJob) SetProgress(p *StreamProgress) {
	job.progress = p
}
