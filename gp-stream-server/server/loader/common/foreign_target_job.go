package common

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine/executor"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc"
)

type ForeignTargetJob interface {

	// GetDatabaseConnectionConfig returns config to establish a database connection
	GetDatabaseConnectionConfig() shared.GreenplumConnection

	// GetConfigKey returns config key of the job
	GetConfigKey() string

	// GetExternalTablePrefix returns the prefix used by the external table
	GetExternalTablePrefix() string

	// GetConfigCommonContainer returns the config which implements ConfigCommonContainer interface
	GetConfigCommonContainer() shared.ConfigCommonContainer

	// InitTargetWriter creates the target writer and init it
	InitTargetWriter() (TargetWriter, error)

	// GetBatchCommitOptions returns batch commit options, such as max rows and intervals
	GetBatchCommitOptions() shared.ConfigCommit

	// SetJobLogger sets the job logger of the job
	SetJobLogger(logger gpss.Logger)
}

// GreenplumSourceForeignTargetJob is a skeleton job which contains common logic of all different type jobs to export data
// from gpdb to foreign targets.
// We use template pattern here
// Some specific behaviors for different type jobs are delegated to GreenplumSourceForeignTargetJob.job for polymorphism
type GreenplumSourceForeignTargetJob struct {
	services.JobLogger
	mu                 *sync.Mutex
	info               *gpss.JobInfo
	initOptions        *gpss.JobInitOptions
	serverConfig       *common.Config
	connectionFactory  ConnectionFactory
	databaseConnection db.GPDBConnection
	sourceReader       SourceReader
	targetWriter       TargetWriter
	batchFlow          *Batch

	writableExternalTable *db.TableExpression
	gpfdistServer         gpfdist.Server
	// we perform data unloading from greenplum source to foreign targets via writable external table with gpfdist protocol,
	// therefore a job corresponds a gpfdist session
	gpfdistSession gpfdist.Session

	totalAffectedRows int64
	totalRejectedRows int64

	foreignTargetJob ForeignTargetJob
}

func NewGPSourceJob(info *gpss.JobInfo, serverConfig *common.Config, gpfdistServer gpfdist.Server, foreignTargetJob ForeignTargetJob) *GreenplumSourceForeignTargetJob {
	return &GreenplumSourceForeignTargetJob{
		mu:                &sync.Mutex{},
		info:              info,
		serverConfig:      serverConfig,
		connectionFactory: &DefaultConnectionFactory{},
		gpfdistServer:     gpfdistServer,
		totalAffectedRows: gpss.UnknownRows,
		totalRejectedRows: gpss.UnknownRows,
		foreignTargetJob:  foreignTargetJob,
	}
}

func (job *GreenplumSourceForeignTargetJob) GetInfo() gpss.JobInfo {
	return *job.info
}

func (job *GreenplumSourceForeignTargetJob) Prepare(ctx context.Context, p interface{}) (err error) {
	job.mu.Lock()
	defer func() {
		job.mu.Unlock()
		if err != nil {
			err = util.ErrWrap(err, "job failed to prepare")
			job.clean()
		}
	}()
	if err = job.initLogger(); err != nil {
		return
	}
	// bind logger to current context
	ctx = job.NewContextWithLogger(ctx)
	job.foreignTargetJob.SetJobLogger(job)

	if p == nil {
		job.initOptions = &gpss.JobInitOptions{}
	} else {
		job.initOptions = p.(*gpss.JobInitOptions)
	}

	// prepare and validate database connection, install extensions
	if err = job.initDatabaseConnection(ctx); err != nil {
		return
	}

	// start to build the pipeline, data flows from upstream to downstream as below:
	// 		upstream --------------------------------------------------------------> downstream

	// pipeline:
	// 		source reader ----------> throttleFlow ----------> batchFlow ----------> targetWriter

	// pipeline with push/pull directions:
	// 		source reader --(push)--> throttleFlow <--(pull)-- batchFlow <--(pull)-- targetWriter
	throttleFlow := flow.NewThrottle(job.info.Name, 0)
	throttleFlow.SetLogger(job)

	// init source reader
	if err = job.initSourceReader(); err != nil {
		return
	}
	// link source reader -> throttleFlow
	job.sourceReader.LinkDownstream(throttleFlow)

	// init batchFlow and link throttleFlow -> batchFlow
	job.initBatchFlow(throttleFlow)

	// init target writer and link batchFlow -> targetWriter
	if job.targetWriter, err = job.foreignTargetJob.InitTargetWriter(); err != nil {
		return
	}
	job.targetWriter.LinkUpstream(job.batchFlow)

	gpfdistSessionKey := fmt.Sprintf("/%s/%s", job.foreignTargetJob.GetExternalTablePrefix(), job.writableExternalTable)

	// link batchFlow -> gpfdist server
	// attach write session to serve segment gpfdist write requests
	session := gpfdist.NewWriteSession(gpfdistSessionKey)
	session.SetLogger(job)
	session.SetOutput(job.sourceReader.(*GPDBSourceReader))
	job.gpfdistServer.SessionAttach(session)
	job.gpfdistSession = session
	return
}

func (job *GreenplumSourceForeignTargetJob) Do(ctx context.Context) (err error) {
	ctx = job.NewContextWithLogger(ctx)
	var isCtxDone = new(uint32)
	*isCtxDone = 0
	defer func() {
		if err == nil {
			if atomic.LoadUint32(isCtxDone) > 0 {
				err = gpss.ErrStoppedByUser
			}
		} else {
			job.Errorf("Job %s failed: %s", job.info.Name, err.Error())
		}
		job.mu.Lock()
		defer job.mu.Unlock()
		job.clean()
	}()
	job.gpfdistSession.SetContext(ctx)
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

	batchNum := int64(0)
	totalRows := int64(0)
	batchRows := int64(0)

	for {
		if batchRows, err = job.doJobBatch(ctx, batchNum); err != nil {
			return
		}
		totalRows += batchRows
		batchNum++
		//If there are more data in the channel to process
		if job.batchFlow.IsDrained() {
			job.Debugf("Data loading of job %s finished", job.info.Name)
			break
		}
	}
	// check if there's error during reader running
	if readerErr := job.sourceReader.Err(); readerErr != nil {
		err = readerErr
	}
	job.Infof("Job finished: %s, total rows:%d", job.info.Name, totalRows)
	return
}

func (job *GreenplumSourceForeignTargetJob) doJobBatch(ctx context.Context, batchNum int64) (rows int64, err error) {
	job.Debugf("Start batch %v", batchNum)
	batchCtx, cancel := context.WithCancel(ctx)
	ready := job.batchFlow.Start(batchCtx)
	defer func() {
		cancel()
		reason := job.batchFlow.Wait()
		job.Debugf("batch %v finished,reason:%v", batchNum, reason.String())
	}()

	defer func() {
		if err != nil {
			job.Errorf("err exec job batch. %v+", err)
		}
	}()
	_, ok := <-ready
	if !ok {
		// idle batch, return
		return
	}

	if err = job.targetWriter.Write(ctx); err != nil {
		// Non-recoverable error
		err = util.ErrWrap(err, "Failed to execute batch")
		return
	}

	if err = job.targetWriter.Commit(); err != nil {
		return
	}

	job.addTotalAffectedRows(job.batchFlow.Rows)
	if err = job.emitBatchFinishedEvent(); err != nil {
		return
	}
	return job.batchFlow.Rows, nil
}

// emitBatchFinishedEvent emits an event when a batch is finished
func (job *GreenplumSourceForeignTargetJob) emitBatchFinishedEvent() error {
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

func (job *GreenplumSourceForeignTargetJob) DryRun(req interface{}, stream grpc.ServerStream) error {
	return nil
}

func (job *GreenplumSourceForeignTargetJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: job.totalAffectedRows,
		TotalRejectedRows: job.totalRejectedRows,
	}
}

func (job *GreenplumSourceForeignTargetJob) clean() {
	// If there is error during clean, log and continue.
	// Clean as mush as possible.
	job.Infof("start to clean resource of job:%v ...", job.info.ID)
	if job.sourceReader != nil {
		job.sourceReader.Close()
	}
	if job.gpfdistSession != nil {
		job.gpfdistServer.SessionDetach(job.gpfdistSession.Key())
	}
	if job.targetWriter != nil {
		if err := job.targetWriter.Close(); err != nil {
			job.Errorf("job failed to close target writer, reason: %v", err)
		}
	}
	if job.writableExternalTable != nil {
		// it seems that there is no need to reuse writable external table, so we always drop it
		if _, err := job.databaseConnection.ExecSQLQuery(db.NewDropTableQuery(job.writableExternalTable, true)); err != nil {
			job.Errorf("job failed to drop writable external table, reason: %v", err)
		}
	}
	if job.databaseConnection != nil {
		if err := job.databaseConnection.Close(); err != nil {
			job.Errorf("job failed to clean db connection, reason: %v", err)
		}
	}
	job.CloseLogger()
}

func (job *GreenplumSourceForeignTargetJob) addTotalAffectedRows(rows int64) {
	if job.totalAffectedRows == gpss.UnknownRows {
		job.totalAffectedRows = rows
	} else {
		job.totalAffectedRows += rows
	}
}

// initDatabaseConnection
// 1.establish a database connection
// 2.check if database is doing recover
// 3.install extension to database
func (job *GreenplumSourceForeignTargetJob) initDatabaseConnection(ctx context.Context) (err error) {
	config := job.foreignTargetJob.GetDatabaseConnectionConfig()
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

func (job *GreenplumSourceForeignTargetJob) initSourceReader() (err error) {
	var (
		columns    []db.ColumnType
		mapping    executor.Mapping
		conn       = job.databaseConnection
		unionQuery = db.NewUnionQuery()
		container  = job.foreignTargetJob.GetConfigCommonContainer()
		inputs     = container.GetGreenplumInputs()
	)
	for _, input := range inputs {
		if input.IsCustomQuery() {
			unionQuery.Append(input.Query)
			continue
		}
		if len(input.Mapping) == 0 && input.Transformer == nil {
			if columns, err = conn.DescribeTable(input.Schema, input.Table); err != nil {
				return err
			}
			mapping = executor.NewSimpleExpressionMapping()
			for _, column := range columns {
				mapping.AddMapping(column.Name(), column.Name())
			}
		} else {
			if mapping, err = executor.CreateMapping(conn, input.Schema, input.Mapping, input.Transformer); err != nil {
				return err
			}
		}
		q := mapping.ToSelectQuery(db.NewTableExpression(input.Schema, input.Table), true, false, input.Filter)
		unionQuery.AppendQuery(q)
	}

	if job.writableExternalTable, columns, err = job.createWritableExternalTable(unionQuery); err != nil {
		return err
	}

	var (
		e    = db.NewInsertQuery(job.writableExternalTable, nil, unionQuery)
		exec = executor.NewSimpleExecutor(e)
	)

	if !job.initOptions.SkipExplain {
		if err = exec.Check(conn); err != nil {
			return
		}
	}
	sourceReader := NewGPDBSourceReader(conn, exec, columns)
	sourceReader.SetLogger(job)
	job.sourceReader = sourceReader
	return nil
}

// createWritableExternalTable creates the writable external table used for the job,
// currently, if we want to create a writable external table, we have the following 2 ways:
//  1. create with columns: CREATE WRITABLE EXTERNAL TABLE <table_name> ( <column_name> <data_type> [, ...] )
//     e.g. CREATE WRITABLE EXTERNAL TABLE t (name text,age int) ...
//  2. create with another table: CREATE WRITABLE EXTERNAL TABLE <table_name> ( like <other_table> )
//     e.g. CREATE WRITABLE EXTERNAL TABLE t (like t1) ...
//
// In our design, our user can specify gpdb source in 3 ways:
//  1. table with udf transformer
//  2. table with mapping
//  3. custom query
//
// It's not so easy to analyse column names and types.
// Fortunately there's a grammar: CREATE TABLE AS ..., refer: https://www.postgresql.org/docs/8.1/sql-createtableas.html
//
//	e.g. CREATE TABLE t AS (select 1 as a1, "a" as b1);
//
// PostgreSQL will analyse column names and types from the query for us.
//
// But external table doesn't support "create external table <table_name> as ...", so we use an ordinary temp table as bridge,
// the steps are as following:
// 1.create a temp table "t" according to the source query
// 2.create writable table like "t"
func (job *GreenplumSourceForeignTargetJob) createWritableExternalTable(unionQuery db.SQLQuery) (*db.TableExpression, []db.ColumnType, error) {
	// 1. create temp table
	tmpTable := db.NewTempTableExpression()
	createTempTable := db.NewCreateTableAsQuery(tmpTable, unionQuery, true)
	if _, err := job.databaseConnection.ExecSQLQuery(createTempTable); err != nil {
		job.Info(createTempTable.Construct())
		return nil, nil, err
	}
	defer func() {
		_, _ = job.databaseConnection.ExecSQLQuery(db.NewDropTableQuery(tmpTable, false))
	}()

	currentTempSchema, err := job.databaseConnection.CurrentTempSchema()
	if err != nil {
		return nil, nil, err
	}
	columns, err := job.databaseConnection.DescribeTable(currentTempSchema, tmpTable.GetRawName())
	if err != nil {
		return nil, nil, err
	}

	// 2. create writable external table
	externalTableConfig := exttable.ExternalTableConfig{
		GpfdistAddress: job.serverConfig.GpfdistAddress(),
		GpfdistEncrypt: job.serverConfig.GpfdistUseSSL(),
		Prefix:         job.foreignTargetJob.GetExternalTablePrefix(),
		JobKey:         job.foreignTargetJob.GetConfigKey(),
		ServerID:       job.serverConfig.GetServerID(),
		JobInfo:        job,
	}

	container := job.foreignTargetJob.GetConfigCommonContainer()
	inputs := container.GetGreenplumInputs()
	workSchema := container.GetMetadata().Schema
	if workSchema == "" {
		workSchema = inputs[0].Schema
	}

	desc := exttable.NewGpfdistExtTableDesc()
	desc.SetWritable(true)
	desc.SetSourceSchema(tmpTable.GetRawSchema()).SetSourceTable(tmpTable.GetRawName())
	desc.SetDestSchema(workSchema)
	// gp5 doesn't support "FORCE QUOTE *", so list columns one by one here
	desc.SetFormat("CSV").SetOption("FORCE QUOTE " + db.FormatColumnsToString(columns, false))
	desc.SetConfig(externalTableConfig)

	if err := desc.DecideDestSchemaAndTable(workSchema, !job.serverConfig.ReuseTables()); err != nil {
		return nil, nil, err
	}
	externalTable, err := exttable.CreateExtTable(job.NewContextWithLogger(context.Background()), desc, job.databaseConnection, job.serverConfig.ReuseTables())
	if err != nil {
		return nil, nil, err
	}
	return db.NewTableExpression(externalTable.Desc.DestSchema, externalTable.Desc.DestTable), columns, nil
}

// initBatchFlow will create a batch flow and link its upstream
func (job *GreenplumSourceForeignTargetJob) initBatchFlow(upstream flow.GetFlow) {
	commitOptions := job.foreignTargetJob.GetBatchCommitOptions()
	// init batch flow and link throttleFlow -> batch flow
	interval := time.Duration(commitOptions.Interval) * time.Millisecond
	// ProgressHistory is not required here.
	job.batchFlow = NewBatch(commitOptions.MaxRow, interval)
	job.batchFlow.LinkUpstream(upstream)
}

func (job *GreenplumSourceForeignTargetJob) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "GreenplumSourceForeignTargetJob GetPBInfo failed") }()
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

func (job *GreenplumSourceForeignTargetJob) SetConnectionFactory(connectionFactory ConnectionFactory) {
	job.connectionFactory = connectionFactory
}

func (job *GreenplumSourceForeignTargetJob) initLogger() (err error) {
	splitLogByJob := job.serverConfig.GetSplitLogByJob()
	job.SetLoggerJobId(job.info.ID)
	if splitLogByJob == "" {
		// use global logger
		job.SetLogger(gpss.Glogger)
		return nil
	}
	// use split logger
	logName := fmt.Sprintf("gpss-%s", job.info.Name)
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
