package kafkaload

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"

	"github.com/pivotal/gp-stream-server/plugin"

	"google.golang.org/grpc"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	lc "github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	gpkafkaPrefix        = "gpkafkaload"
	kafkaPropertyGroupID = "group.id"
	sqlGetSegmentNum     = `select count(*) from gp_segment_configuration where content > -1 and role = 'p';`
	sqlMaxExternalSegs   = `select setting from pg_settings where name = 'gp_external_max_segs';`
)

// errors
var (
	errorJobReaderIsNil       = errors.New("kj.Reader is nil")
	errorJobOffsetIsNil       = errors.New("kj.offset is nil")
	errOffsetsEmpty           = errors.New("offsets are empty")
	errEarliestLatestNotMatch = errors.New("kafka earliest and latest offset do not match")
	ErrOffsetGapDetected      = errors.New("offset gap detected")
	errJobProgressIsNil       = errors.New("job progress is nil")
	errSQLResultEmpty         = errors.New("sql result is empty")
)

var _ gpss.Job = (*KafkaJob)(nil)

// KafkaJob implements the Job interface grabing data from kafka.
type KafkaJob struct {
	services.JobLogger

	mu           *sync.Mutex
	info         *gpss.JobInfo
	DBConn       db.GPDBConnection
	CurrentBatch *Batch
	Reader       *KafkaReader
	Engine       engine.LoadEngine
	Format       format.Container
	offset       *jobOffsetOptions
	config       *kafkaconfig.ForeignSourceJobConfig
	useMeta      bool
	// whether we should extract kafka message headers
	useHeader       bool
	gpfdistServer   gpfdist.Server
	historyStore    *KafkaHistoryStore
	historyInDB     bool
	multipleOutputs bool
	serverConfig    *common.Config

	// progress stuff
	progress *lc.StreamProgress
	/*
		progress logger
		internal use
		reused when Init func are called multi times
	*/
	plogger gpss.Logger

	totalAffectedRows int64
	totalRejectedRows int64

	dryrunM *dryrunMock // test only
	// if set, will show error sql query in ext engine
	includeErrorProcessInDryrun bool
	// For Do test
	mockReader bool

	transformer plugin.Transformer
}

type dryrunMock struct {
	mc        kafkaMetadataConsumer
	consumers []kafkaConsumer
	segNum    int
	flow      *flow.Valve
}

// JobOptions is option for kafka job
type JobOptions struct {
	Config        *kafkaconfig.ForeignSourceJobConfig
	ServerConfig  *common.Config
	GpfdistServer gpfdist.Server
	// job info
	Id                          string
	Name                        string
	Yaml                        []byte
	DB                          db.GPDBConnection // if set will use it instead of connect to a real db
	IncludeErrorProcessInDryRun bool
}

// NewJob creates KafkaJob struct
func NewJob(options *JobOptions) (kj *KafkaJob, err error) {
	jobInfo := newJobInfo(options)
	config := options.Config
	serverConfig := options.ServerConfig
	gpfdistServer := options.GpfdistServer
	var (
		jobFmt  format.Container
		key     = config.Input.Key
		value   = config.Input.Value
		meta    = config.Input.Meta
		header  = config.Input.Header
		present = 0
	)
	if key != nil {
		present++
	}
	if value != nil {
		present++
	}
	if meta != nil {
		present++
	}
	if header != nil {
		present++
	}
	if present > 1 {
		jobFmt, err = format.NewMultiFormatContainer(key, value, meta, header)
	} else {
		// present==1, must be key!=nil or value!=nil
		if key != nil {
			// CustomSourceDataFormat can only be handled by multi container
			if _, ok := key.(*shared.CustomSourceDataFormat); ok {
				jobFmt, err = format.NewMultiFormatContainerFromSingleSource(key, nil)
			} else {
				jobFmt, err = format.NewSingleFormatContainer(key, kafkaconfig.DataLocationKey)
			}
		} else {
			if _, ok := value.(*shared.CustomSourceDataFormat); ok {
				jobFmt, err = format.NewMultiFormatContainerFromSingleSource(nil, value)
			} else {
				jobFmt, err = format.NewSingleFormatContainer(value, kafkaconfig.DataLocationValue)
			}
		}
	}
	kj = &KafkaJob{
		info:                        jobInfo,
		Format:                      jobFmt,
		config:                      config,
		serverConfig:                serverConfig,
		gpfdistServer:               gpfdistServer,
		useMeta:                     meta != nil,
		useHeader:                   header != nil,
		mu:                          &sync.Mutex{},
		includeErrorProcessInDryrun: options.IncludeErrorProcessInDryRun,
		DBConn:                      options.DB, // only used for dryrun, should be setupped in normal mode
		totalAffectedRows:           gpss.UnknownRows,
		totalRejectedRows:           gpss.UnknownRows,
	}
	return
}

// GetInfo returns the job info
func (kj *KafkaJob) GetInfo() gpss.JobInfo {
	return *kj.info
}

func (kj *KafkaJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: kj.totalAffectedRows,
		TotalRejectedRows: kj.totalRejectedRows,
	}
}

func (kj *KafkaJob) dryrunPrepare(ctx context.Context, p interface{}) error {
	// TODO:
	// get all SQL paths, when return, print all SQLs outside
	// inject mockdb into engine
	// hint other paths
	config := kj.config

	internalDB, err := kj.setupDBConn(ctx)
	if nil != err {
		return err
	}

	if conn, ok := kj.DBConn.(*db.PseudoConnection); ok {
		if err := conn.SetConnection(internalDB); err != nil {
			return err
		}
		kj.DBConn = conn
	} else {
		return errors.New("not pass a db.PseudoDB for dry run")
	}

	var pdb = kj.DBConn.(*db.PseudoConnection)
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: kj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: kj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpkafkaPrefix,
			JobKey:         getJobKey(config),
			ServerID:       kj.serverConfig.GetServerID(),
			JobInfo:        kj,
		},
		Reuse:                       kj.serverConfig.ReuseTables(),
		Staging:                     config.Commit.SaveFailingBatch,
		AutoRecover:                 config.Commit.RecoverFailingBatch,
		IncludeErrorProcessInDryRun: kj.includeErrorProcessInDryrun,
	}

	Engine := ext.NewExternalTableEngine(kj.DBConn, engineConfig)
	Engine.SetLogger(kj)
	kj.Engine = Engine
	err = Engine.Init(config, kj.Format)
	if err != nil {
		return err
	}

	if err = kj.DBConn.CreateExtensions(); err != nil {
		return err
	}

	if err = kj.initTransformer(ctx); err != nil {
		return err
	}

	// We need to create history table if needed, so use the internalDB
	kj.historyStore, err = NewKafkaMetaStore(config, internalDB, true)
	if err != nil {
		return err
	}
	kj.historyStore.SetLogger(kj)

	if err = Engine.Check(); err != nil {
		return err
	}

	if _, err = Engine.Execute(); err != nil {
		return err
	}

	htp := config.NewDefaultHistoryTableProvider()
	tables := htp.GetHistoryTables()
	for _, table := range tables {
		pdb.Append("tracking table name: %s", table)
	}

	progressLogFile := fmt.Sprintf("%s_%s.log", kj.getProgressLogNameByJob(), time.Now().Format(gpss.DateTimeStampForLogger))
	pdb.Append("progress log file name: %s", progressLogFile)

	extTable := Engine.GetExtTable()
	extTableConfig := extTable.Desc.Config
	errorLimit, err := shared.NewErrorLimit(extTableConfig.ErrorLimit)
	if err != nil {
		return err
	}
	errCount, errPercent, err := errorLimit.Get()
	if err != nil {
		return err
	}
	if errCount != 0 || errPercent != 0 {
		errorCheckQuery := Engine.GetErrorLogSQL(time.Now().Format(gpss.DateTimeFormat), "")
		pdb.Append("error sql query: %s", errorCheckQuery)
		pdb.Append("clean up error table: SELECT gp_truncate_error_log('%s')", extTable.QuotedTableName)
	}

	keys := config.GetConfigKeys()
	for _, key := range keys {
		backupTable := ext.GetBackupTableName(key)
		if backupTable != "" {
			pdb.Append("get failing batch query: SELECT * FROM %s", backupTable)
		}
	}

	if "" != kj.config.Task.PrepareSQL {
		pdb.Append("prepare sql: %s", kj.config.Task.PrepareSQL)
	}
	if "" != kj.config.Task.TeardownSQL {
		pdb.Append("teardown sql: %s", kj.config.Task.TeardownSQL)
	}

	return nil
}

// Prepare returns error early if possible.
func (kj *KafkaJob) Prepare(ctx context.Context, p interface{}) (err error) {
	kj.Lock()
	defer kj.Unlock()

	if err = kj.initLogger(); err != nil {
		return
	}
	kj.Infof("start job, id:%s, name:%s", kj.info.ID, kj.info.Name)
	kj.Debugf("job yml:\n%s", util.MaskSensitiveFields(string(kj.info.Yaml)))
	// bind logger to current context
	ctx = kj.NewContextWithLogger(ctx)

	defer func() {
		// no matter there is error or not, we should close metadataConsumer.
		if kj.Reader != nil && kj.Reader.metadataConsumer != nil {
			kj.Info("close metadata consumer")
			kj.Reader.metadataConsumer.Close()
		}
		if nil == err {
			return
		}
		// only print final status when err is not nil in Prepare(),
		// because if err is nil, final status is printed in Do()
		kj.printFinalStatus(err)
		err = util.ErrWrap(err, "ForeignSourceKafka job failed to prepare")
		kj.Errorf("err exec job prepare, %+v", err)
		kj.closeReaderAndDB()
		if kj.Reader != nil {
			kj.Reader.closeConsumers()
		}
	}()
	var opts *gpss.JobInitOptions
	if p == nil || reflect.ValueOf(p).IsNil() {
		opts = &gpss.JobInitOptions{}
	} else {
		opts = p.(*gpss.JobInitOptions)
	}
	kj.offset, err = newJobOffsetOptions(opts.OffsetType, opts.OffsetValue)
	if nil != err {
		return
	}
	config := kj.config
	kj.DBConn, err = kj.setupDBConn(ctx)
	if nil != err {
		return
	}
	if err = db.IsDoingRecover(kj.DBConn); err != nil {
		return
	}

	if len(config.GetGreenplumOutputs()) > 1 {
		kj.multipleOutputs = true
	}
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: kj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: kj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpkafkaPrefix,
			JobKey:         getJobKey(config),
			ServerID:       kj.serverConfig.GetServerID(),
			JobInfo:        kj,
		},
		Reuse:        kj.serverConfig.ReuseTables(),
		Staging:      config.Commit.SaveFailingBatch,
		AutoRecover:  config.Commit.RecoverFailingBatch,
		MultiOutputs: kj.multipleOutputs,
	}
	engine := ext.NewExternalTableEngine(kj.DBConn, engineConfig)
	engine.SetLogger(kj)
	kj.Engine = engine
	err = kj.Engine.Init(config, kj.Format)
	if err != nil {
		return
	}
	if err = kj.DBConn.CreateExtensions(); nil != err {
		return
	}
	// Do not do explain check if skip-explain is set
	if !opts.SkipExplain {
		if err = kj.Engine.Check(); nil != err {
			return
		}
	}

	// init transformer
	if err = kj.initTransformer(ctx); err != nil {
		return
	}

	kj.historyStore, err = NewKafkaMetaStore(config, kj.DBConn, false)
	if err != nil {
		return
	}
	kj.historyStore.SetLogger(kj)

	kj.Infof("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s.%s>", kj.getName(),
		kj.config.Source.Brokers, kj.config.Source.Topic,
		config.DBConnection.Host, config.DBConnection.Database,
		config.GetGreenplumOutput().Schema, config.GetGreenplumOutput().Table)

	throttleFlow := flow.NewThrottle(kj.getName(), 0)
	throttleFlow.SetLogger(kj)

	// new & init reader
	builder := NewKafkaConsumerBuilder(config.Source.Brokers, config.Properties, config.Commit.Consistency)
	kj.Reader = NewKafkaReader(config, kj.Format, kj.getName(), kj.useMeta, kj.useHeader, config.Input.BinaryHeaders, builder, kj.transformer)
	kj.Reader.SetLogger(kj)
	if err = kj.Reader.Init(opts.QuitAtEOF); err != nil {
		return
	}
	if err = kj.Reader.InitConsumers(); err != nil {
		return
	}

	kj.setHistoryInDb()
	var targetOffsets []tableOffsets
	if kj.historyInDB {
		// lock history table if it is not partial partitions
		if kj.needLockHistory() {
			err = kj.historyStore.LockHistory()
			if err != nil {
				return util.ErrWrap(err, "fail to lock history table")
			}
		}
		targetOffsets, err = kj.historyStore.LoadHistory(ctx)
	} else {
		var history map[int32]int64
		history, err = kj.Reader.GetCommittedOffsets()
		targetOffsets = kj.historyToTargetOffsets(history)
	}
	if err != nil {
		return
	}
	if err = kj.initKafkaReaderOffsets(targetOffsets); nil != err {
		return
	}
	if err = kj.Reader.InitWorkers(kj.historyStore.GetPartitionOffsets()); err != nil {
		return
	}
	kj.historyStore.Init(kj.Reader.Offsets)
	//set flow for both reader and batch
	kj.Reader.SetFlow(throttleFlow)

	idleDuration := time.Duration(0)
	// Wait for infinite time if kj.config.Commit.IdleDuration is 0 or -1.
	if kj.config.Commit.IdleDuration > 0 {
		idleDuration = time.Duration(kj.config.Commit.IdleDuration) * time.Millisecond
	}

	kj.CurrentBatch = NewBatch(kj.config.Commit.MaxRow,
		time.Duration(kj.config.Commit.Interval)*time.Millisecond,
		idleDuration,
		kj.historyStore.ProcessMetadata,
		throttleFlow)
	//setup gpfdist
	uid, err := kj.Engine.GetEngineUniqueID()
	if err != nil {
		return
	}

	// attach read session to serve segment gpfdist read requests
	sessionKey := fmt.Sprintf("/%s/%s", gpkafkaPrefix, uid)
	session := gpfdist.NewReadSession(sessionKey)
	session.SetLogger(kj)
	session.SetInput(kj.CurrentBatch)
	kj.gpfdistServer.SessionAttach(session)

	if err = kj.initPlogger(); nil != err {
		return
	}
	kj.progress = lc.NewStreamProgress(kj.historyStore, kj.plogger)
	kj.progress.SetLogger(kj)
	return
}

func (kj *KafkaJob) needLockHistory() bool {
	return kj.config.Source.Partitions == ""
}

// historyToPartitionOffsets converts high-level consumer offsets to partition offsets
func (kj *KafkaJob) historyToTargetOffsets(history map[int32]int64) []tableOffsets {
	targetOffsets := make([]tableOffsets, 0)
	htp := kj.config.NewDefaultHistoryTableProvider()
	targets := htp.GetHistoryTables()
	for target := range targets {
		toff := tableOffsets{
			table:   target,
			offsets: history,
		}
		targetOffsets = append(targetOffsets, toff)
	}
	return targetOffsets
}

func (kj *KafkaJob) setHistoryInDb() {
	consistency := kj.config.Commit.Consistency
	if !useHighLevelConsumer && consistency != shared.ConsistencyEmpty {
		kj.Warnf("consistency will be ignored if group.id property is not set")
	}
	kj.Debugf("consistency: %v", consistency)
	if !useHighLevelConsumer || consistency == shared.ConsistencyStrong || consistency == shared.ConsistencyEmpty {
		kj.historyInDB = true
	} else {
		kj.historyInDB = false
	}
}

// A workaround for mock test.
func (kj *KafkaJob) readerStart(ctx context.Context) {
	if kj.mockReader {
		return
	}
	kj.Reader.Start(ctx)
}

// A workaround for mock test.
func (kj *KafkaJob) readerClose(withAbort bool) {
	if kj.mockReader {
		return
	}
	kj.Reader.Close(false)
}

// trigger EOF after "QuitAtEOFAfter"
func triggerEOF(ctx context.Context, kj *KafkaJob) {
	quitAtEOFAfter := kj.config.Schedule.QuitAtEOFAfter
	date := time.Now().Format("2006-01-02")
	quitAtEOFAfter = strings.Join([]string{date, quitAtEOFAfter}, " ")
	datetime, error := time.ParseInLocation("2006-01-02 15:04:05", quitAtEOFAfter, time.Local)
	if error != nil {
		kj.Infof("ParseInLocation time error %v", error)
		return
	}
	kj.Infof("Trigger QuitAtEOF at %s", datetime)
	now := time.Now()
	quitAtEofDuration := time.NewTimer(datetime.Sub(now))
	select {
	case <-ctx.Done():
		quitAtEofDuration.Stop()
		return
	case <-quitAtEofDuration.C:
		kj.Reader.quitAtEOF.Set()
	}
}

// Do will do the real work until job is stopped or encounters an error.
func (kj *KafkaJob) Do(ctx context.Context) (err error) {
	// bind logger to current context
	ctx = kj.NewContextWithLogger(ctx)

	var startTime, endTime string
	var isCtxDone = new(uint32)
	*isCtxDone = 0
	var pre_sql, td_sql string
	if nil != kj.config {
		pre_sql = kj.config.Task.PrepareSQL
		td_sql = kj.config.Task.TeardownSQL
	}
	prepareTeardownTask := db.NewPrepareTeardownTask(pre_sql, td_sql, kj.DBConn)

	defer func() {
		if err == nil {
			if atomic.LoadUint32(isCtxDone) > 0 {
				err = gpss.ErrStoppedByUser
			}
		} else {
			cliErrMsg := err.Error()
			// Following SQL is only valid if error is data error.
			// The end time is not accurate for now. Limit results by the start time only.
			sql := kj.Engine.(*ext.ExternalTableEngine).GetErrorLogSQL(startTime, "")
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			kj.Errorf("Job %s failed: %s", kj.getName(), cliErrMsg)
		}

		taskErr := prepareTeardownTask.ExecuteTask(ctx, db.TEARDOWN_TASK)
		if taskErr != nil {
			err = taskErr
		}

		kj.printFinalStatus(err)

		kj.Lock()
		defer kj.Unlock()
		kj.clean()
	}()
	kj.readerStart(ctx)
	go func() {
		// if ctx is done, should return as soon as possible.
		<-ctx.Done()
		kj.Lock()
		defer kj.Unlock()
		kj.readerClose(false)
		atomic.StoreUint32(isCtxDone, 1)
	}()

	// Just for test
	if kj.mockReader {
	out:
		for {
			select {
			case <-ctx.Done():
				if atomic.LoadUint32(isCtxDone) > 0 {
					break out
				}
			default:
				continue
			}
		}
		return nil
	}
	startTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}

	err = prepareTeardownTask.ExecuteTask(ctx, db.PREPARE_TASK)
	if err != nil {
		return
	}

	batchNum := int64(0)
	batchTask := lc.NewBatchTask(kj.config.Task.BatchSQL, int64(kj.config.Task.BatchInterval), kj.DBConn)

	var totalInserted, batchResult map[string]int64
	totalInserted = make(map[string]int64)

	// trigger EOF atter "QuitAtEOFAfter"
	if kj.config.Schedule.QuitAtEOFAfter != "" {
		go triggerEOF(ctx, kj)
	}

	kj.info.NeedResetRetryTimes = false
	running := true
	for running {
		batchResult, err = kj.doJobBatch(batchNum)
		if err != nil {
			return
		}
		// If kj.doJobBatch succeed, reset job kj's used retry times to 0.
		kj.info.NeedResetRetryTimes = true
		if kj.CurrentBatch.empty && kj.config.Commit.IdleDuration > 0 {
			running = false
			// Close the reader here to force all reader worker to quit.
			kj.Reader.Close(true)
		}

		for table, rows := range batchResult {
			if totalRows, ok := totalInserted[table]; ok {
				totalInserted[table] = totalRows + rows
			} else {
				totalInserted[table] = rows
			}
		}
		//batch task should be done in batch.go
		err = batchTask.ExecuteTaskOnBatchInterval(ctx, batchNum)
		if err != nil {
			return
		}
		batchNum++
		//If there are more data in the channel to process
		if kj.CurrentBatch.IsDrained() {
			kj.Debugf("Data loading of job %s finished", kj.getName())
			break
		}
	}

	err = batchTask.ExecuteTask(ctx, batchNum-1)
	if err != nil {
		return
	}

	endTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}

	rowsRejected, err := kj.Engine.(*ext.ExternalTableEngine).GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	for table, rowsInserted := range totalInserted {
		kj.Report(table, rowsInserted, rowsRejected, kj.progress)
	}
	return
}

func (kj *KafkaJob) DryRun(req interface{}, stream grpc.ServerStream) (err error) {
	var parameters *api.DryrunRequest
	if req != nil {
		parameters = req.(*api.DryrunRequest)
		kj.includeErrorProcessInDryrun = parameters.GetIncludeErrorProcess()
	}
	pdb := db.NewPseudoConnection()
	kj.DBConn = pdb
	var ctx = stream.Context()

	err = kj.dryrunPrepare(ctx, nil)
	if err != nil {
		return err
	}
	got := pdb.ToString()
	info := kj.GetInfo()
	desc := gpss.Description{
		JobID:   info.ID,
		JobName: info.Name,
		JobType: "KafkaJob",
		Result:  got,
	}
	description, err := desc.Yaml()
	if err != nil {
		return
	}
	resp := &api.DryrunResponse{Description: description}
	err = stream.SendMsg(resp)
	if err != nil {
		return err
	}
	err1 := kj.dryrunDo(ctx)
	return err1
}

func (kj *KafkaJob) printFinalStatus(err error) {
	if err == nil {
		kj.Infof("job finished, id: %s, name: %s, status: %s, message: %s",
			kj.info.ID, kj.info.Name, gpss.JobStatusSuccess, gpss.StatusMsgSuccess)
	} else {
		if err == gpss.ErrStoppedByUser {
			kj.Infof("job finished, id: %s, name: %s, status: %s, message: %v",
				kj.info.ID, kj.info.Name, gpss.JobStatusStopped, err)
		} else {
			kj.Errorf("job finished, id: %s, name: %s, status: %s, message: %v",
				kj.info.ID, kj.info.Name, gpss.JobStatusError, err)
		}
	}
}

// jobOffsetOptions is used to reset offset when start or continue a job
type jobOffsetOptions struct {
	typ int
	val string
}

// newJobOffsetOptions return a pointer to JobOffsetOptions, the param typ must be one of JobOffsetType, else an err is return
func newJobOffsetOptions(typ int, value string) (opt *jobOffsetOptions, err error) {
	defer func() { err = util.ErrWrap(err, "newJobOffsetOptions") }()
	switch typ {
	case common.JobOffsetTypeFromEarliest, common.JobOffsetTypeFromLatest, common.JobOffsetTypeFromTimestamp:
	default:
		return
	}
	opt = &jobOffsetOptions{
		typ: typ,
		val: value,
	}
	return
}

func (kj *KafkaJob) setupDBConn(ctx context.Context) (conn db.GPDBConnection, err error) {
	defer func() { err = util.ErrWrap(err, "setupDBConn failed to connect to database") }()
	dsn := db.NewDataSourceName(kj.config.DBConnection.Database, kj.config.DBConnection.User, kj.config.DBConnection.Password, kj.config.DBConnection.Host, kj.config.DBConnection.Port, kj.getName())
	databaseClientCerts := kj.serverConfig.GetDatabaseClientSSLConfig()
	if databaseClientCerts != nil {
		dsn.CustomSSLCerts(databaseClientCerts.CertFile, databaseClientCerts.KeyFile, databaseClientCerts.CAFile)
	}
	conn, err = db.OpenDBConn(ctx, dsn)
	return
}

// Subscribe will return a channel which will receive the progress message.
// The stream will be closed when context is done or the stream buffer is full.
// Each time calling the function will get an independent stream.
func (kj *KafkaJob) Subscribe(ctx context.Context) (stream <-chan *lc.BatchProgress, err error) {
	if nil == kj.progress {
		return nil, errJobProgressIsNil
	}
	stream, err = kj.progress.Subscribe(ctx)
	return
}

func (kj *KafkaJob) Lock() {
	kj.mu.Lock()
}

func (kj *KafkaJob) Unlock() {
	kj.mu.Unlock()
}

func (kj *KafkaJob) closeReaderAndDB() {
	if kj.Reader != nil {
		kj.Reader.Close(true)
	}
	if kj.DBConn != nil {
		if kj.Engine != nil {
			if err := kj.Engine.Clean(); err != nil {
				kj.Warnf("fail to clean engine: error %v", err)
			}
		}
		if kj.historyInDB && kj.historyStore != nil && kj.needLockHistory() {
			if err := kj.historyStore.UnlockHistory(); err != nil {
				kj.Warnf("fail to unlock history table: err %v", err)
			}
		}
		if err := kj.DBConn.Close(); err != nil {
			kj.Warnf("fail to close DB connection: error %v", err)
		}
	}
}

func (kj *KafkaJob) EndProgress() {
	kj.progress.EndProgress()
}

// clean resources
func (kj *KafkaJob) clean() {
	if kj.mockReader {
		return
	}
	var err error
	defer func() {
		kj.EndProgress()
		//wait kafka reader to stop
		<-kj.Reader.done.Listen()
		kj.Reader.closeConsumers()
		if nil != err {
			kj.Warnf("Job %s clean failed: %v", kj.getName(), err)
		}
		kj.CloseLogger()
	}()
	kj.closeReaderAndDB()
}

func (kj *KafkaJob) resetEngine(infoCh chan KafkaDataInfo) (err error) {
	tables := make([]string, 0)
	if kj.multipleOutputs && !kj.Reader.aligned {
		info, ok := <-infoCh
		if !ok {
			kj.Debugf("empty info chan")
			return
		}
		if ok && !info.Aligned {
			tables = kj.historyStore.GetTargetByOffsets(info)
			kj.Debugf("get data info %d[%d], target tables %v", info.PartitionID, info.Offset, tables)
		}
	} else {
		go func() { <-infoCh }()
	}
	return kj.Engine.ResetExecs(tables)
}

func (kj *KafkaJob) doJobBatch(batchNum int64) (exeResult map[string]int64, err error) {
	kj.Debugf("Start batch %v", batchNum)
	kj.historyStore.Reset()
	ready, infoCh := kj.CurrentBatch.Start()
	if kj.config.Commit.IdleDuration == 0 {
		// By default we will start the batch SQL eagerly.
		// Catch the ready signal in another goroutine.
		go func() { <-ready }()
	} else {
		// Wait until kafka data is ready
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
	}

	// reset engine executors by offset info
	err = kj.resetEngine(infoCh)
	if err != nil {
		return
	}
	//insert data and history into gpdb in one transaction
	err = kj.Engine.Begin()
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			// No way to handle error of Rollback.
			if e := kj.Engine.Rollback(); e != nil {
				kj.Errorf("rollback failed. %v+", e)
			}
			kj.Debugf("rollback the batch %v due to %v", batchNum, err)
		}
	}()

	//record start time
	now, err := kj.DBConn.GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch start time from DB")
		return
	}

	startTime := now
	exeResult, err = kj.Engine.(*ext.ExternalTableEngine).Execute()
	if err != nil {
		recovered, ok := err.(*ext.LogicalErrorRedirected)
		if !ok {
			// Non-recoverable error
			err = util.ErrWrap(err, "Failed to execute batch")
			return
		}
		kj.Warningf("Expression error encountered job %s batch %v: %v", kj.getName(), batchNum, recovered)
		// Expression error is successfully recovered, continue loading.
	}
	now, err = kj.DBConn.GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch end time from DB")
		return
	}
	endTime := now

	var rowsRejected int64
	consistency := kj.config.Commit.Consistency
	if kj.historyInDB {
		err = kj.historyStore.SaveHistory(startTime, endTime)
	} else if consistency == shared.ConsistencyAtMost {
		err = kj.Reader.Commit(kj.historyStore.nextInsertOffset)
	}
	if err != nil {
		err = util.ErrWrap(err, "Failed to save history before commit")
		return
	}
	rowsRejected, err = kj.Engine.(*ext.ExternalTableEngine).GetRejected(startTime, endTime)
	if err != nil {
		err = util.ErrWrap(err, "failed to get reject rows number")
		return
	}
	kj.addTotalRejectedRows(rowsRejected)

	err = kj.Engine.Commit()
	if err != nil {
		return
	}

	if !kj.historyInDB && consistency == shared.ConsistencyAtLeast {
		err = kj.Reader.Commit(kj.historyStore.nextInsertOffset)
	}
	if err != nil {
		err = util.ErrWrap(err, "Failed to save history after commit")
		return
	}

	transferred := kj.progress.GetTransferred()

	// record progress
	for table, rowsInserted := range exeResult {
		kj.Debugf("Batch result %v %v: transferred %v, inserted %v, rejected %v, table %v", kj.getName(),
			batchNum, transferred, rowsInserted, rowsRejected, table)
		kj.addTotalAffectedRows(rowsInserted)
		progressMessage := lc.NewProgressMessage(batchNum, startTime, endTime, transferred, rowsInserted, rowsRejected)
		err = kj.progress.RecordProgressForBatch(progressMessage)
		if err != nil {
			return
		}
	}
	kj.emitBatchFinishedEvent()
	return
}

// emitBatchFinishedEvent emits an event when a batch is finished
func (kj *KafkaJob) emitBatchFinishedEvent() {
	e := event.StatusEvent{
		JobName:           kj.getName(),
		JobID:             kj.getID(),
		From:              gpss.JobStatusRunning,
		To:                gpss.JobStatusRunning,
		Message:           "",
		JobYaml:           kj.GetInfo().Yaml,
		TotalAffectedRows: kj.totalAffectedRows,
		TotalRejectedRows: kj.totalRejectedRows,
	}
	if err := event.EmitStatusEvent(e); nil != err {
		kj.Warnf("KafkaJob.doJobBatch emit event: %v failed: %v", e.Str(), err)
	}
}

// getJobKey generates job key based on config key and partitions
// jobKey is used in external table hash only
func getJobKey(c *kafkaconfig.ForeignSourceJobConfig) string {
	jobKey := c.GetConfigKey()
	if c.Source.Partitions != "" {
		parts := c.Source.GetPartitions()
		return generateJobkey(jobKey, parts)
	}
	return jobKey
}

func generateJobkey(jobKey string, parts []int) string {
	hasher := md5.New()
	_, _ = hasher.Write([]byte(jobKey))
	byteBuf := bytes.NewBuffer([]byte{})
	for _, part := range parts {
		_ = binary.Write(byteBuf, binary.LittleEndian, uint32(part))
	}
	_, _ = hasher.Write(byteBuf.Bytes())
	result := hasher.Sum(nil)
	return hex.EncodeToString(result)
}

// readerIsNil checks kj.reader is nil, if true, an error is return
func (kj *KafkaJob) readerIsNil() (err error) {
	if nil == kj.Reader {
		err = errorJobReaderIsNil
	}
	return
}

// offsetIsNil checks kj.offset is nil, if true, an error is return
func (kj *KafkaJob) offsetIsNil() (err error) {
	if nil == kj.offset {
		err = errorJobOffsetIsNil
	}
	return
}

// setOffsetWithPriority set kj.reader offset with priority by params order
// set offset by current param, if find a new offset which doesn't exist in previous level, then use it
func (kj *KafkaJob) setOffsetWithPriority(offsets ...map[int32]int64) (resultMap map[int32]int64, err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithPriority") }()
	count := len(offsets)
	if 0 == count {
		err = errOffsetsEmpty
		return
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	resultMap = offsets[0]
	for i := 1; i < count; i++ {
		current := offsets[i]
		for partition, offset := range current {
			key := partition
			if _, ok := resultMap[key]; !ok {
				resultMap[key] = offset
			}
		}
	}

	return
}

func offsetSlice2Map(offsets []kafka.TopicPartition) map[int32]int64 {
	offsetMap := make(map[int32]int64)
	for _, v := range offsets {
		offsetMap[v.Partition] = int64(v.Offset)
	}
	return offsetMap
}

// default earliest, if it exists in dbOffsets, verify offset range within [earliest, latest]
// if not exists in dbOffsets, then use it
func (kj *KafkaJob) setOffsetWithoutForce(dbOffsets, earliest, latest map[int32]int64) (resultMap map[int32]int64, err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithoutForce") }()
	resultMap = make(map[int32]int64)
	if err = kj.readerIsNil(); nil != err {
		return
	}
	for partitionID, earliestOffset := range earliest {
		dbPartitionOffset, ok := dbOffsets[partitionID]
		// set offset as earliest if there is no record in db
		if !ok || dbPartitionOffset < 0 {
			resultMap[partitionID] = earliest[partitionID]
			continue
		}
		// replace with db
		resultMap[partitionID] = dbPartitionOffset
		latestOffset, ok2 := latest[partitionID]
		if !ok2 {
			err = errEarliestLatestNotMatch
			return
		}
		within, err1 := util.IsWithinRangeInt64(dbPartitionOffset, earliestOffset, latestOffset)
		if nil != err1 {
			err = err1
			return
		}
		// no force, there is gap
		if !within {
			switch kj.config.Source.FallbackOffset {
			case kafkaconfig.FallbackEarliest:
				kj.Infof("kafka offset gap detected,fallback to earliest offset of partition %v", partitionID)
				resultMap[partitionID] = earliest[partitionID]
			case kafkaconfig.FallbackLatest:
				kj.Infof("kafka offset gap detected,fallback to latest offset of partition %v", partitionID)
				resultMap[partitionID] = latest[partitionID]
			default:
				return nil, util.ErrWrapf(ErrOffsetGapDetected, "history partition %v offset: %v  out of range [%v, %v]",
					partitionID, dbPartitionOffset, earliestOffset, latestOffset)
			}
		}
	}
	if 0 == len(resultMap) {
		err = errOffsetsEmpty
	}
	return
}

func (kj *KafkaJob) setOffsetByForce(earliest, latest map[int32]int64) (offsets map[int32]int64, err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetByForce") }()
	if err = kj.offsetIsNil(); nil != err {
		return
	}
	switch kj.offset.typ {
	case common.JobOffsetTypeFromEarliest:
		return kj.setOffsetWithPriority(earliest)
	case common.JobOffsetTypeFromLatest:
		return kj.setOffsetWithPriority(latest)
	case common.JobOffsetTypeFromTimestamp:
		timestampOffsets, err1 := kj.offsetValue2TimestampOffset()
		fmt.Printf("Debug got timestamp offsets: %v\n", timestampOffsets)
		if nil != err1 {
			err = err1
			return
		}
		return kj.setOffsetWithPriority(timestampOffsets)
	}
	return
}

func (kj *KafkaJob) offsetValue2TimestampOffset() (timestampOffsets map[int32]int64, err error) {
	defer func() { err = util.ErrWrap(err, "offsetValue2TimestampOffset") }()
	if err = kj.offsetIsNil(); nil != err {
		return
	}
	tmsp, err := strconv.ParseInt(kj.offset.val, 10, 64)
	if nil != err {
		err = errors.Wrapf(err, "fail to convert input force reset val: %v to timestamp", kj.offset.val)
		return
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	offsets, err := kj.Reader.OffsetsForTimes(tmsp)
	if nil != err {
		err = errors.Wrapf(err, "fail to get offfset from timestamp: %v", tmsp)
	}
	timestampOffsets = offsetSlice2Map(offsets)
	return
}

// initKafkaReaderOffsets function inits reader offset by func(historyOffset, forceResetOption, kafkaOffset)
// the relation between historyOffset, forceResetOption and kafkaOffset (offset from kafka information) seems
// a little confused, but can be summarized to some principals below:
//  1. force reset option is prior. if one of the force options is set, then use force option first
//     1.1 if JobOffsetTypeFromEarliest is set, then use the earliest offset
//     1.2 JobOffsetTypeFromLatest is same with 1.1
//     1.3 if JobOffsetTypeFromTimestamp is set
//     1.3.1 use timesatmp to find the next nearest offset:
//     which is the first offset later than the input timestamp
//     1.3.2 if can not find the next nearest offset:
//     that means you want to read from future, and we will return the last offset of every partition
//  2. if a partition from kafka doesn't exist in historyOffset:
//     then use the earliest offset in kafka
//  3. rule: no force , no gap:
//     if a partition from kafka exists in historyOffset,
//     the OffsetFromHistory must be within [EarliestOffsetFromKafka, LatestOffsetFromKafka], else an error is return
//     use the OffsetFromHistory
func (kj *KafkaJob) initKafkaReaderOffsets(targetOffsets []tableOffsets) (err error) {
	earliest, latest, err := kj.Reader.GetKafkaOffsets()
	if err != nil {
		return
	}
	kj.Debugf("earliest: %v", earliest)
	kj.Debugf("latest: %v", latest)
	toffs := make([]tableOffsets, 0)
	var offsets map[int32]int64
	for _, toff := range targetOffsets {
		kj.Debugf("dbOffsets: %v", toff.offsets)
		if nil != kj.offset {
			offsets, err = kj.setOffsetByForce(earliest, latest)
		} else {
			offsets, err = kj.setOffsetWithoutForce(toff.offsets, earliest, latest)
		}
		if err != nil {
			return
		}
		toff.offsets = offsets
		toffs = append(toffs, toff)
	}
	kj.Debugf("new target offsets: %v", targetOffsets)
	err = kj.historyStore.SetPartitionOffsets(toffs)
	if err != nil {
		return
	}
	partOffs := kj.historyStore.GetPartitionOffsets()
	for part, offs := range partOffs {
		kj.Reader.Offsets[part] = offs[0]
	}
	kj.Debugf("reader offsets: %v", kj.Reader.Offsets)
	// TODO when force reset, record reset history before batch
	return
}

// initPlogger inits kj.plogger.
// if the kj.plogger has already been inited, it will be resused
// else it will new a plogger.
func (kj *KafkaJob) initPlogger() (err error) {
	if nil != kj.plogger {
		return nil
	}
	logName := kj.getProgressLogNameByJob()
	pdir := kj.serverConfig.GetLoggingDir()
	plogger, err := services.NewProgressLogger(&services.LoggerOption{ProgramName: logName, Dir: pdir})
	if nil != err {
		return
	}
	kj.plogger = plogger
	return
}

// progress_{jobname}_{jobid}
// the legnth of jobid is 8 characters at most
func (kj *KafkaJob) getProgressLogNameByJob() string {
	return composeProgressName(kj.getName(), kj.getID())
}

func (kj *KafkaJob) EstimateLoad() (int, error) {
	// partitions * (1 + transformers)
	var (
		partitions int
		err        error
	)
	if partitions, err = kj.countPartitions(); err != nil {
		return 0, err
	}
	return partitions * (1 + kj.countTransformers()), nil
}

func (kj *KafkaJob) countPartitions() (int, error) {
	var (
		config   = kj.config
		builder  *KafkaConsumerBuilder
		consumer *kafka.Consumer
		err      error
	)
	builder = NewKafkaConsumerBuilder(
		config.Source.Brokers,
		config.Properties,
		config.Commit.Consistency,
	)
	if consumer, err = builder.NewMetadataConsumer(); err != nil {
		return 0, err
	}
	defer consumer.Close()

	var (
		topic    = config.Source.Topic
		metadata *kafka.Metadata
	)
	// Get metadata for the topic
	if metadata, err = consumer.GetMetadata(&topic, false, 5000); err != nil {
		return 0, err
	}
	return len(metadata.Topics[topic].Partitions), nil
}

func (kj *KafkaJob) countTransformers() int {
	if kj.config.Input.Transformer == nil {
		return 0
	}
	return 1
}

// progress log name related
const (
	progressLogPrefix = "progress"
	jobIdRuneLen      = 8
	unknownName       = "jobname"
	unknownID         = "jobID"
)

func composeProgressName(jobName, jobID string) string {
	if "" == jobName {
		jobName = unknownName
	}
	if "" == jobID {
		jobID = unknownID
	}
	var plogName = make([]string, 0)

	rid := []rune(jobID)
	idLen := jobIdRuneLen
	if len(rid) < jobIdRuneLen {
		idLen = len(rid)
	}
	id := string(rid[:idLen])
	plogName = append(plogName, progressLogPrefix)
	plogName = append(plogName, jobName)
	plogName = append(plogName, id)
	return strings.Join(plogName, "_")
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
		Type:                    gpss.JobTypeForeignSourceKafka,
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

func (kj *KafkaJob) getName() string {
	return kj.info.Name
}

func (kj *KafkaJob) getID() string {
	return kj.info.ID
}

// PBInfo returns proto JobInfo.
func (kj *KafkaJob) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "KafkaJob GetPBInfo failed") }()
	config := kj.config
	conf := jobconfig.NewJobConfig(config, nil, nil, nil)
	v3, err := parse.JobConfigToV3(conf)
	if err != nil {
		return nil, err
	}
	for _, t := range v3.Targets {
		// remove the password
		t.Gpdb.Password = ""
	}
	yaml, err := v3.Yaml()
	if err != nil {
		return nil, err
	}
	return &api.JobInfo{
		Id:                kj.getID(),
		Name:              kj.getName(),
		YamlContent:       string(yaml),
		TotalAffectedRows: kj.totalAffectedRows,
		TotalRejectedRows: kj.totalRejectedRows,
	}, nil
}

var (
	errMsgInvalidPartitionID = "Partition ID is invalid"
	errMsgPartitionNotFound  = "Partition not found"
)

// GetJobPartitionStatus is the implementation of RPC call, spefcific for kafka jobs.
func (kj *KafkaJob) GetJobPartitionStatus(partitionID int32) (offset int64, eof bool, err error) {
	if partitionID < 0 {
		err = status.Error(codes.NotFound, errMsgInvalidPartitionID)
		return
	}
	for i := 0; i < len(kj.Reader.Workers); i++ {
		if partitionID == kj.Reader.Workers[i].GetPartitionID() {
			offset, eof = kj.Reader.Workers[i].GetOffsetInfo()
			return
		}
	}
	err = status.Error(codes.NotFound, errMsgPartitionNotFound)
	return
}

func (kj *KafkaJob) getMaxExternalSegs() (segNum int, err error) {
	if nil != kj.dryrunM {
		return kj.dryrunM.segNum, nil
	}
	var num0, num1 int
	if num0, err = kj.getRealSegmentNum(); nil != err {
		return
	}
	if num1, err = kj.getExternalSegmentNum(); nil != err {
		return
	}
	if num0 < num1 {
		return num0, nil
	}
	return num1, nil
}

// get external segment number of db
func (kj *KafkaJob) getExternalSegmentNum() (segNum int, err error) {
	var result []int
	err = kj.DBConn.Select(&result, sqlMaxExternalSegs)
	if nil != err {
		return
	}
	if 0 == len(result) {
		err = errSQLResultEmpty
		return
	}
	segNum = result[0]
	return
}

// get real segment number of db
func (kj *KafkaJob) getRealSegmentNum() (segNum int, err error) {
	var result []int
	err = kj.DBConn.Select(&result, sqlGetSegmentNum)
	if nil != err {
		return
	}
	if 0 == len(result) {
		err = errSQLResultEmpty
		return
	}
	segNum = result[0]
	return
}

// set dryrun mock if possible.
func (kj *KafkaJob) setDryrunMock() {
	if nil == kj.dryrunM {
		return
	}
	if nil != kj.Reader {
		kj.Reader.metadataConsumer = kj.dryrunM.mc
		kj.Reader.consumers = kj.dryrunM.consumers
	}
}

func (kj *KafkaJob) initReaderForDryRun(ctx context.Context) (reader *KafkaReader, err error) {
	jcfg := kj.config
	delete(jcfg.Properties, kafkaPropertyGroupID) // unset kafka group_id, do not auto commit offset to kafka server

	builder := NewKafkaConsumerBuilder(jcfg.Source.Brokers, jcfg.Properties, jcfg.Commit.Consistency)
	reader = NewKafkaReader(jcfg, kj.Format, kj.getName(), kj.useMeta, kj.useHeader, jcfg.Input.BinaryHeaders, builder, kj.transformer)
	reader.SetLogger(kj)
	kj.Reader = reader
	kj.setDryrunMock() // set dryrun mocks
	defer func() {
		if kj.Reader.metadataConsumer != nil {
			kj.Debug("close metadata consumer for dryrun")
			kj.Reader.metadataConsumer.Close()
		}
	}()
	if err = reader.initSimple(); err != nil {
		return nil, err
	}
	if err = reader.InitConsumers(); err != nil {
		return nil, err
	}
	kj.historyStore, err = NewKafkaMetaStore(jcfg, kj.DBConn, true)
	if err != nil {
		return nil, util.ErrWrap(err, "fail to create history store")
	}
	kj.historyStore.SetLogger(kj)

	kj.setHistoryInDb()
	var targetOffsets []tableOffsets
	if kj.historyInDB {
		// lock history table if it is not partial partitions
		if kj.needLockHistory() {
			err = kj.historyStore.LockHistory()
			if err != nil {
				return nil, util.ErrWrap(err, "fail to lock history table")
			}
		}
		historyTables := KafkaGetTargetHistoryTables(jcfg)
		targetOffsets, err = KafkaLoadHistory(ctx, kj.DBConn, historyTables)
	} else {
		var history map[int32]int64
		history, err = kj.Reader.GetCommittedOffsets()
		targetOffsets = kj.historyToTargetOffsets(history)
	}
	if err != nil {
		return
	}
	if err = kj.initKafkaReaderOffsets(targetOffsets); nil != err {
		return nil, err
	}
	err = reader.InitWorkers(kj.historyStore.GetPartitionOffsets())
	if nil != err {
		return nil, err
	}
	return
}

// dryrunDo mocks job's do function
// reader reads data
// set flow in gpfdist server
// open and close flow for each batch
// release resources before return
// should return nil if ctx is done
// return as soon as possible when ctx is done
// clean resources:
//  1. close kafka consumer
//  2. close DB
//  3. FlowManager.Delete()
func (kj *KafkaJob) dryrunDo(ctx context.Context) (err error) {
	defer kj.DBConn.Close()
	// init kafka reader
	reader, err := kj.initReaderForDryRun(ctx)
	if nil != err {
		return err
	}
	defer reader.closeAllWorkers()

	// how do we know when insert sql is unblocked?
	segmentNum, err := kj.getMaxExternalSegs()
	if nil != err {
		return err
	}

	// ********* begin of Flow register and unregister *********
	valve := flow.NewValve()
	if nil != kj.dryrunM {
		valve = kj.dryrunM.flow
		kj.Info("set dryrun mock valve")
	}
	uid, err := kj.Engine.GetEngineUniqueID()
	if nil != err {
		return err
	}

	// attach read session to serve segment gpfdist read requests
	sessionKey := fmt.Sprintf("/%s/%s", gpkafkaPrefix, uid)
	session := gpfdist.NewReadSession(sessionKey)
	session.SetLogger(kj)
	session.SetInput(valve)
	kj.gpfdistServer.SessionAttach(session)
	defer kj.gpfdistServer.SessionDetach(sessionKey)

	// send data to flow
	// 1. poll batch, send all data to flow
	// 2. close flow
	// 3. turn on flow until all segments got an EOF from gpss
	// 4. stop consume when ctx is done
	// 5. always poll ignore eof
	var sendErr error
	sendFunc := func(ctx context.Context) bool {
		valve.TurnOn()
		data, err := reader.pollBatchOfAllPartitions(ctx, kj.Format)
		if nil != err {
			sendErr = err
			return false
		}
		for _, d := range data {
			valve.Put(ctx, d)
		}
		valve.Close()
		return true
	}

	for sendFunc(ctx) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-valve.WaitNilCount(segmentNum):
		}
	}
	return sendErr
}

func (kj *KafkaJob) addTotalAffectedRows(rows int64) {
	if kj.totalAffectedRows == gpss.UnknownRows {
		kj.totalAffectedRows = rows
	} else {
		kj.totalAffectedRows += rows
	}
}

func (kj *KafkaJob) addTotalRejectedRows(rows int64) {
	if kj.totalRejectedRows == gpss.UnknownRows {
		kj.totalRejectedRows = rows
	} else {
		kj.totalRejectedRows += rows
	}
}

func (kj *KafkaJob) initTransformer(ctx context.Context) (err error) {
	config := kj.config.Input.Transformer
	if config == nil {
		kj.Infof("transformer for job:%v is nil, ignore it", kj.getName())
		return
	}
	transformer := plugin.QueryTransformer(config.Path)
	if transformer == nil {
		transformer, err = plugin.AddTransformer(ctx, config)
		if err != nil {
			return err
		}
	}
	kj.transformer = transformer
	return
}

func (kj *KafkaJob) initLogger() (err error) {
	splitLogByJob := kj.serverConfig.GetSplitLogByJob()
	defer kj.SetLoggerJobId(kj.info.ID)
	if splitLogByJob == "" {
		// use global logger
		kj.SetLogger(gpss.Glogger)
		return nil
	}
	// use split logger
	logName := fmt.Sprintf("gpss_%s", kj.info.Name)
	loggerOptions := &services.LoggerOption{
		ProgramName:   logName,
		Dir:           kj.serverConfig.GetLoggingDir(),
		BackendLevel:  kj.serverConfig.GetBackendLogLevel(),
		FrontendLevel: kj.serverConfig.GetFrontendLogLevel(),
	}
	split, err := services.NewJobLogger(loggerOptions)
	if err != nil {
		return err
	}
	kj.SetLogger(split)
	return nil
}
