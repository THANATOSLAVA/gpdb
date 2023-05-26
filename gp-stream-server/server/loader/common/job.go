package common

import (
	"context"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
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
	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc"
	"sync"
	"sync/atomic"
	"time"
)

var _ gpss.Job = (*BatchedJob)(nil)

type Job interface {

	// GetDatabaseConnectionConfig returns config to establish a database connection
	GetDatabaseConnectionConfig() shared.GreenplumConnection

	// InitFormatContainer returns the format container of the job
	InitFormatContainer() (format.Container, error)

	// GetConfigKey returns config key of the job
	GetConfigKey() string

	// GetExternalTablePrefix return the prefix used by the external table
	GetExternalTablePrefix() string

	// GetConfigCommonContainer return the config which implements ConfigCommonContainer interface
	GetConfigCommonContainer() shared.ConfigCommonContainer

	// InitSourceReader creates the source reader and init it
	InitSourceReader(initOptions gpss.JobInitOptions, offsetHistoryStore OffsetHistoryStore) (SourceReader, error)

	// InitOffsetHistoryStore creates the history offset store
	InitOffsetHistoryStore(conn db.GPDBConnection) (OffsetHistoryStore, error)

	// GetBatchCommitOptions returns batch commit options, such as max rows and intervals
	GetBatchCommitOptions() rabbitmqconfig.ConfigRabbitmqCommit

	// GetConsistency returns consistency,such as strong|at-least|at-most
	GetConsistency() string

	// GetPrepareTeardownTaskOptions returns options to create prepare sql and teardown sql task
	GetPrepareTeardownTaskOptions() rabbitmqconfig.ConfigTask

	// SetJobLogger sets the job logger of the job
	SetJobLogger(logger gpss.Logger)
}

// BatchedJob is a skeleton job which contains common logic of all different type jobs
// We use template pattern here, BatchedJob extracts common logic from KafkaJob, but it's more abstract,
// Some specific behaviors for different type jobs are delegated to BatchedJob.job for polymorphism
// We expect it to be reused in the future, not only just for rabbitMQ queue and stream job
type BatchedJob struct {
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
	batchFlow           *Batch
	batchOffsetRecorder *OffsetRecorder
	flowManager         flow.FlowManager
	offsetHistoryStore  OffsetHistoryStore
	totalAffectedRows   int64
	totalRejectedRows   int64

	job Job
}

type JobOptions struct {
	Config       *rabbitmqconfig.Config
	ServerConfig *common.Config
	FlowManager  flow.FlowManager

	// job info
	Name string
	Yaml []byte
}

func NewJobInfo(options *JobOptions) (info *gpss.JobInfo) {
	// set name and id
	name := options.Name
	id := options.Config.GetConfigKey()
	if "" == name {
		name = id
	}
	schedule := options.Config.Schedule
	info = &gpss.JobInfo{
		Type:                    gpss.JobTypeRabbitMQ,
		Name:                    name,
		ID:                      id,
		Yaml:                    options.Yaml,
		MaxRetries:              schedule.MaxRetries,
		RetryInterval:           schedule.GetRetryInterval(),
		RunningDuration:         schedule.GetRunningDuration(),
		AutoStopRestartInterval: schedule.GetAutoStopRestartInterval(),
		MaxRestartTimes:         schedule.GetMaxRestartTimes(),
		QuitAtEOFAfter:          schedule.GetQuitAtEOFAfter(),
	}
	return
}

func NewBatchedJob(info *gpss.JobInfo, options *JobOptions, delegated Job) *BatchedJob {
	return &BatchedJob{
		mu:                  &sync.Mutex{},
		info:                info,
		serverConfig:        options.ServerConfig,
		connectionFactory:   &DefaultConnectionFactory{},
		flowManager:         options.FlowManager,
		totalAffectedRows:   gpss.UnknownRows,
		totalRejectedRows:   gpss.UnknownRows,
		job:                 delegated,
		batchOffsetRecorder: NewOffsetRecorder(),
	}
}

func (job *BatchedJob) GetInfo() gpss.JobInfo {
	return *job.info
}

func (job *BatchedJob) Prepare(ctx context.Context, p interface{}) (err error) {
	job.mu.Lock()
	defer func() {
		job.mu.Unlock()
		if err != nil {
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
	job.job.SetJobLogger(job)

	// init options, such as: force-reset-offset, quit-at-eof
	if p == nil {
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
	if formatContainer, err = job.job.InitFormatContainer(); err != nil {
		return
	}

	// prepare load engine
	if err = job.initLoadEngine(formatContainer); err != nil {
		return
	}

	// init offset history store if needed
	if job.offsetHistoryStore, err = job.job.InitOffsetHistoryStore(job.databaseConnection); err != nil {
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
	throttleFlow := flow.NewThrottle(job.info.Name, 0)
	throttleFlow.SetLogger(job)

	// init batchFlow and link throttleFlow -> batchFlow
	job.initBatchFlow(throttleFlow)

	// init source reader
	if job.sourceReader, err = job.job.InitSourceReader(*job.initOptions, job.offsetHistoryStore); err != nil {
		return
	}
	// link source reader -> throttleFlow
	job.sourceReader.LinkDownstream(throttleFlow)

	if listener, ok := job.sourceReader.(BatchListener); ok {
		job.batchFlow.AddListener(listener)
		job.batchFlow.AddListener(job.batchOffsetRecorder)
	}

	//setup gpfdist
	uid, err := job.loadEngine.GetEngineUniqueID()
	if err != nil {
		return
	}
	// link batchFlow -> gpfdist server
	job.flowManager.Add(job.job.GetExternalTablePrefix(), uid, job.batchFlow)
	return
}

func (job *BatchedJob) Do(ctx context.Context) (err error) {
	ctx = job.NewContextWithLogger(ctx)
	var startTime, endTime string
	var isCtxDone = new(uint32)
	*isCtxDone = 0
	defer func() {
		if err == nil {
			if atomic.LoadUint32(isCtxDone) > 0 {
				err = gpss.ErrStoppedByUser
			}
		} else {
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

		job.mu.Lock()
		defer job.mu.Unlock()
		job.clean()
	}()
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

	var totalInserted, batchResult map[string]int64
	totalInserted = make(map[string]int64)

	for {
		job.batchOffsetRecorder.Reset()
		if batchResult, err = job.doJobBatch(batchNum); err != nil {
			return
		}
		for table, rows := range batchResult {
			if totalRows, ok := totalInserted[table]; ok {
				totalInserted[table] = totalRows + rows
			} else {
				totalInserted[table] = rows
			}
		}
		//batch task should be done in batch.go
		if err = batchTask.ExecuteTaskOnBatchInterval(ctx, batchNum); err != nil {
			return
		}
		batchNum++
		//If there are more data in the channel to process
		if job.batchFlow.IsDrained() {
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
	job.Infof("Job finished: %s", job.info.Name)
	return
}

func (job *BatchedJob) doJobBatch(batchNum int64) (exeResult map[string]int64, err error) {
	job.Debugf("Start batch %v", batchNum)
	job.batchFlow.Start()
	defer func() {
		reason := job.batchFlow.Wait()
		job.Debugf("batch %v finished,reason:%v", batchNum, reason.String())
	}()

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
	if startTime, err = job.loadEngine.GetConnection().GetDBTime(); err != nil {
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
	if endTime, err = job.loadEngine.GetConnection().GetDBTime(); err != nil {
		err = util.ErrWrap(err, "Failed to get batch end time from DB")
		return
	}
	beginOffsets, endOffsets := job.batchOffsetRecorder.GetOffsets()
	if err = job.offsetHistoryStore.SaveOffset(beginOffsets, endOffsets, startTime, endTime); err != nil {
		return
	}

	consistency := job.job.GetConsistency()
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

	// TODO record and report job progress
	for _, rowsInserted := range exeResult {
		job.addTotalAffectedRows(rowsInserted)
	}
	if err = job.emitBatchFinishedEvent(); err != nil {
		return
	}
	return
}

// emitBatchEvent emit an event when a batch is finished
func (job *BatchedJob) emitBatchFinishedEvent() error {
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

func (job *BatchedJob) DryRun(req interface{}, stream grpc.ServerStream) error {
	return nil
}

func (job *BatchedJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: job.totalAffectedRows,
		TotalRejectedRows: job.totalRejectedRows,
	}
}

func (job *BatchedJob) clean() {
	if job.sourceReader != nil {
		job.sourceReader.Close()
	}
	// If there is error during clean, log and continue.
	// Clean as mush as possible.
	if job.loadEngine != nil {
		uid, err := job.loadEngine.GetEngineUniqueID()
		if err == nil {
			job.flowManager.Delete(job.job.GetExternalTablePrefix(), uid)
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
	job.CloseLogger()
}

func (job *BatchedJob) addTotalAffectedRows(rows int64) {
	if job.totalAffectedRows == gpss.UnknownRows {
		job.totalAffectedRows = rows
	} else {
		job.totalAffectedRows += rows
	}
}

func (job *BatchedJob) addTotalRejectedRows(rows int64) {
	if job.totalRejectedRows == gpss.UnknownRows {
		job.totalRejectedRows = rows
	} else {
		job.totalRejectedRows += rows
	}
}

func (job *BatchedJob) initLogger() (err error) {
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
func (job *BatchedJob) initDatabaseConnection(ctx context.Context) (err error) {
	config := job.job.GetDatabaseConnectionConfig()
	dsn := db.NewDataSourceName(config.Database, config.User, config.Password, config.Host, config.Port)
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

func (job *BatchedJob) initPrepareTeardownTask() {
	options := job.job.GetPrepareTeardownTaskOptions()
	job.prepareTeardownTask = db.NewPrepareTeardownTask(options.PrepareSQL, options.TeardownSQL, job.databaseConnection)
}

func (job *BatchedJob) initBatchTask() *BatchTask {
	options := job.job.GetPrepareTeardownTaskOptions()
	return NewBatchTask(options.BatchSQL, int64(options.BatchInterval), job.databaseConnection)
}

// initLoadEngine create an external table engine and init executor
func (job *BatchedJob) initLoadEngine(formatContainer format.Container) (err error) {
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: job.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: job.serverConfig.GpfdistUseSSL(),
			Prefix:         job.job.GetExternalTablePrefix(),
			JobKey:         job.job.GetConfigKey(),
			ServerID:       job.serverConfig.GetServerID(),
			JobInfo:        job,
		},
		Reuse: job.serverConfig.ReuseTables(),
	}
	loadEngine := ext.NewExternalTableEngine(job.databaseConnection, engineConfig)
	loadEngine.SetLogger(job)
	if err = loadEngine.InitEngineExecutor(job.job.GetConfigCommonContainer(), formatContainer); err != nil {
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

func (job *BatchedJob) initBatchFlow(upstream flow.GetFlow) {
	commitOptions := job.job.GetBatchCommitOptions()
	// init batch flow and link throttleFlow -> batch flow
	interval := time.Duration(commitOptions.Interval) * time.Millisecond
	job.batchFlow = NewBatch(commitOptions.MaxRow, interval)
	job.batchFlow.LinkUpstream(upstream)
}

func (job *BatchedJob) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "BatchedJob GetPBInfo failed") }()
	v3, err := parse.OmniParseToV3(job.GetInfo().Yaml)
	if nil != err {
		return nil, err
	}
	t := v3.GetFirstGPDBTarget()
	t.Password = "" // remove the password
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

func (job *BatchedJob) SetConnectionFactory(connectionFactory ConnectionFactory) {
	job.connectionFactory = connectionFactory
}
