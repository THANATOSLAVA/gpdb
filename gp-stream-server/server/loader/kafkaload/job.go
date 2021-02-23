package kafkaload

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

const gpkafkaPrefix = "gpkafkaload"

var (
	errorJobReaderIsNil       = errors.New("kj.Reader is nil")
	errorJobOffsetIsNil       = errors.New("kj.offset is nil")
	errOffsetsEmpty           = errors.New("offsets are empty")
	errEarliestLatestNotMatch = errors.New("kafka earliest and latest offset do not match")
	ErrOffsetGapDetected      = errors.New("offset gap detected")
	errJobProgressIsNil       = errors.New("job progress is nil")
)

type KafkaJob struct {
	BatchSize    int64
	Interval     int64
	DBConn       db.GPDBConnection
	CurrentBatch *Batch
	Reader       *KafkaReader
	Engine       engine.LoadEngine
	Format       format.Container
	offset       *jobOffsetOptions
	config       *kafkaconfig.Config
	useMeta      bool
	flowManager  flow.FlowManager
	name         string
	historyStore *KafkaHistoryStore
	serverConfig *common.Config

	// progress stuff
	progress *KafkaProgress
	/*
		progress logger
		internal use
		reused when Init func are called multi times
	*/
	plogger gpss.Logger

	yamlContent []byte
}

// JobOption is option for kafka job
type JobOption struct {
	Config       *kafkaconfig.Config
	ServerConfig *common.Config
	Fm           flow.FlowManager
	Name         string
	YamlContent  []byte
}

// NewJob creates KafkaJob struct
func NewJob(option *JobOption) (kj *KafkaJob, err error) {
	config := option.Config
	serverConfig := option.ServerConfig
	fm := option.Fm
	name := option.Name
	var jobFmt format.Container
	key := config.Input.Key
	value := config.Input.Value
	meta := config.Input.Meta
	if meta != nil || (key != nil && value != nil) {
		jobFmt, err = format.NewMultiFormatContainer(key, value, meta)
	} else {
		if key != nil {
			jobFmt, err = format.NewSingleFormatContainer(key, kafkaconfig.DataLocationKey)
		} else {
			jobFmt, err = format.NewSingleFormatContainer(value, kafkaconfig.DataLocationValue)
		}
	}

	//jobFmt, err = format.NewFormatContainer(&config.Input.Option)
	if err != nil {
		return
	}
	kj = &KafkaJob{
		BatchSize:    config.Commit.MaxRow,
		Interval:     config.Commit.Interval,
		Format:       jobFmt,
		config:       config,
		serverConfig: serverConfig,
		flowManager:  fm,
		name:         name,
		useMeta:      meta != nil,
		yamlContent:  option.YamlContent,
	}
	return
}

func (kj *KafkaJob) GetName() string {
	return kj.name
}

func (kj *KafkaJob) GetUniqueKey() string {
	return kj.config.GetConfigKey()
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

// TODO should return struct, but not interface
func setupDBConn(config *kafkaconfig.Config) (conn db.GPDBConnection, err error) {
	defer func() { err = util.ErrWrap(err, "setupDBConn failed to connect to database") }()
	conn, err = db.OpenDBConn(config.DBConnection.Database, config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port)
	return
}

// Subscribe will return a channel which will receive the progress message.
// The stream will be closed when context is done or the stream buffer is full.
// Each time calling the function will get an independent stream.
func (kj *KafkaJob) Subscribe(ctx context.Context) (stream <-chan *BatchProgress, err error) {
	if nil == kj.progress {
		return nil, errJobProgressIsNil
	}
	stream, err = kj.progress.Subscribe(ctx)
	return
}

func (kj *KafkaJob) clean(jobStopCallback job.StopCallback, msg string) (err error) {
	defer func() {
		//wait kafka reader to stop

		<-kj.Reader.DoneChan
		jobStopCallback.Stop(kj, msg)
	}()
	if msg != "" {
		kj.Reader.Close(job.JobStopImmediately)
	}

	err = kj.Engine.Clean()
	if err != nil {
		return
	}

	//close db connection
	if kj.DBConn != nil {
		err = kj.DBConn.Close()
	}
	return
}

func (kj *KafkaJob) Start(jobStopCallback job.StopCallback) {
	var startTime, endTime string
	var err error
	defer func() {
		var cliErrMsg string
		if err != nil {
			cliErrMsg = err.Error()

			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = kj.DBConn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := kj.Engine.GetErrorLogSQL(startTime, endTime)
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			gpss.Glogger.Errorf("Job %s failed: %s", kj.name, cliErrMsg)
		}
		err = kj.clean(jobStopCallback, cliErrMsg)
		if err != nil {
			gpss.Glogger.Warnf("Job %s clean failed: %v", kj.name, err)
		}
		kj.progress.EndProgress()
	}()

	startTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}
	batchNum := int64(0)
	batchTask := NewBatchTask(kj.config, kj.DBConn)

	var rowsInserted, inserted int64
	for {
		inserted, err = kj.doJobBatch(batchNum)
		if err != nil {
			return
		}

		rowsInserted += inserted
		//batch task should be done in batch.go
		err = batchTask.ExecuteTaskOnBatchInterval(batchNum)
		if err != nil {
			return
		}
		batchNum++

		//If there are more data in the channel to process
		if kj.CurrentBatch.IsDrained() {
			gpss.Glogger.Debugf("Data loading of job %s finished", kj.name)
			break
		}
	}

	err = batchTask.ExecuteTask(batchNum - 1)
	if err != nil {
		return
	}

	endTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}

	rowsRejected, err := kj.Engine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	gpss.Glogger.Infof("Job finished: %s", kj.name)
	kj.Report(kj.config.GetOutput().GetTargetTable(), rowsInserted, rowsRejected, kj.progress)
}

func (kj *KafkaJob) doJobBatch(batchNum int64) (inserted int64, err error) {
	gpss.Glogger.Debugf("Start batch %v", batchNum)

	kj.historyStore.Reset()
	kj.CurrentBatch.batchController.start()
	//insert data and history into gpdb in one transaction
	err = kj.Engine.Begin()
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			// No way to handle error of Rollback.
			if e := kj.Engine.Rollback(); e != nil {
				gpss.Glogger.Errorf("rollback failed. %v+", e)
			}
			gpss.Glogger.Debugf("rollback the batch %v due to %v", batchNum, err)
		}
	}()

	//record start time
	now, err := kj.Engine.GetConnection().GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch start time from DB")
		return
	}

	startTime := now
	rowsInserted, err := kj.Engine.Execute()
	if err != nil {
		recovered, ok := err.(*ext.LogicalErrorRedirected)
		if !ok {
			// Non-recoverable error
			err = util.ErrWrap(err, "Failed to execute batch")
			return
		}
		gpss.Glogger.Warningf("Expression error encountered job %s batch %v: %v", kj.name, batchNum, recovered)
		// Expression error is successfully recovered, continue loading.
	}
	now, err = kj.Engine.GetConnection().GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch end time from DB")
		return
	}
	endTime := now

	err = kj.historyStore.SaveHistory(startTime, endTime)
	if err != nil {
		err = util.ErrWrap(err, "Failed to SaveHistory")
		return
	}
	rowsRejected, err := kj.Engine.GetRejected(startTime, endTime)
	if err != nil {
		err = util.ErrWrap(err, "failed to get reject rows number")
		return
	}
	err = kj.Engine.Commit()
	if err != nil {
		return
	}

	transferred := kj.progress.getTransferred()

	gpss.Glogger.Debugf("Batch result %v %v: transferred %v, inserted %v, rejected %v", kj.name,
		batchNum, transferred, rowsInserted, rowsRejected)

	// record progress
	progressMessage := newProgressMessage(batchNum, startTime, endTime, transferred, rowsInserted, rowsRejected)
	err = kj.progress.RecordProgressForBatch(progressMessage)
	if err != nil {
		return
	}
	inserted = rowsInserted
	return
}

// JobInitOptions represent options for job init
type JobInitOptions struct {
	QuitAtEOF      bool
	RandomExtTable bool
	OffsetType     int
	OffsetValue    string
}

// InitJob complete a job object with some customizations from cli command
func (kj *KafkaJob) Init(p interface{}) (err error) {
	var opts *JobInitOptions
	if p == nil {
		opts = &JobInitOptions{}
	} else {
		opts = p.(*JobInitOptions)
	}

	defer func() {
		if err != nil {
			err = util.ErrWrap(err, "InitJob")
			if kj.DBConn != nil {
				// TODO handle err, maybe not needed?
				var _ = kj.DBConn.Close()
			}
			if kj.Reader != nil {
				kj.Reader.Close(job.JobStopImmediately)
			}
		}
	}()

	kj.offset, err = newJobOffsetOptions(opts.OffsetType, opts.OffsetValue)
	if nil != err {
		return
	}
	config := kj.config
	if kj.DBConn, err = setupDBConn(config); nil != err {
		return
	}
	if err = db.IsDoingRecover(kj.DBConn); err != nil {
		return
	}
	builder := NewKafkaConsumerBuilder(config.Source.Brokers, config.Properties)
	kj.Reader = NewKafkaReader(config, kj.Format, kj.name, kj.useMeta, builder)
	engineConfig := &ext.ExternalTableEngineConfig{
		ExtTableConfig: exttable.ExternalTableConfig{
			GpfdistAddress: kj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: kj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpkafkaPrefix,
			JobKey:         getJobKey(config),
			ServerID:       kj.serverConfig.GetServerID(),
		},
		RandomExtTable: opts.RandomExtTable,
		Reuse:          kj.serverConfig.ReuseTables(),
		Staging:        config.Staging,
	}
	kj.Engine = ext.NewExternalTableEngine(kj.DBConn, engineConfig)
	err = kj.Engine.InitEngineExecutor(config, kj.Format)
	if err != nil {
		return
	}
	if err = kj.DBConn.CreateExtension("gpss"); nil != err {
		return
	}
	if err = kj.Engine.Check(); nil != err {
		return
	}

	kj.historyStore, err = NewKafkaMetaStore(config, kj.DBConn)
	if err != nil {
		return
	}
	history, err := kj.historyStore.LoadHistory()
	if err != nil {
		return
	}

	gpss.Glogger.Infof("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", kj.name,
		kj.config.Source.Brokers, kj.config.Source.Topic,
		config.DBConnection.Host, config.DBConnection.Database, config.GetOutput().GetTargetTable())

	throttleFlow := flow.NewThrottle(kj.name, 0)
	if err = kj.Reader.Init(opts.QuitAtEOF); err != nil {
		return
	}

	if err = kj.initKafkaReaderOffsets(history); nil != err {
		return
	}
	if err = kj.Reader.InitWorkers(); err != nil {
		return
	}
	kj.historyStore.Init(kj.Reader.Offsets)
	//set flow for both reader and batch
	kj.Reader.SetFlow(throttleFlow)

	kj.CurrentBatch = NewBatch(kj.BatchSize,
		time.Duration(kj.Interval)*time.Millisecond,
		kj.historyStore,
		throttleFlow)
	//setup gpfdist
	uid, err := kj.Engine.GetEngineUniqueID()
	if err != nil {
		return
	}
	kj.flowManager.Add(gpkafkaPrefix, uid, kj.CurrentBatch)
	if err = kj.initPlogger(); nil != err {
		return
	}
	kj.progress = NewKafkaProgress(kj.historyStore, kj.plogger)
	kj.Reader.Start()
	return
}

// getJobKey generates job key based on config key and partitions
// jobKey is used in external table hash only
func getJobKey(c *kafkaconfig.Config) string {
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

func (kj *KafkaJob) Stop(mode int) {
	kj.Reader.Close(mode)
}

// GetInfo gets job info.
func (kj *KafkaJob) GetInfo() (info job.Info, err error) {
	defer func() { err = util.ErrWrap(err, "KafkaJob GetInfo failed") }()
	config := kj.config
	pb, err := common.JobConfig2SubmitJobRequest(jobconfig.NewJobConfig(config, nil))
	if nil != err {
		return
	}
	return job.Info{
		PB: &jobapi.JobInfo{
			Id:     kj.GetUniqueKey(),
			Name:   kj.name,
			Target: pb.Target,
			Source: pb.Source,
		},
		YamlContent: kj.yamlContent,
	}, nil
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
func (kj *KafkaJob) setOffsetWithPriority(offsets ...map[int32]int64) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithPriority") }()
	count := len(offsets)
	if 0 == count {
		err = errOffsetsEmpty
		return
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	resultMap := offsets[0]
	for i := 1; i < count; i++ {
		current := offsets[i]
		for partition, offset := range current {
			key := partition
			if _, ok := resultMap[key]; !ok {
				resultMap[key] = offset
			}
		}
	}

	kj.Reader.Offsets = resultMap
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
func (kj *KafkaJob) setOffsetWithoutForce(dbOffsets, earliest, latest map[int32]int64) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithoutForce") }()
	var resultMap = make(map[int32]int64)
	for partitionID, earliestOffset := range earliest {
		dbPartitionOffset, ok := dbOffsets[partitionID]
		if !ok {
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
		// no force, no gap
		if !within {
			err = util.ErrWrapf(ErrOffsetGapDetected, "history partition %v offset: %v  out of range [%v, %v]", partitionID, dbPartitionOffset, earliestOffset, latestOffset)
			return
		}
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	kj.Reader.Offsets = resultMap
	if 0 == len(kj.Reader.Offsets) {
		err = errOffsetsEmpty
	}
	return
}

func (kj *KafkaJob) setOffsetByForce(earliest, latest map[int32]int64) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetByForce") }()
	if err = kj.offsetIsNil(); nil != err {
		return
	}
	switch kj.offset.typ {
	case common.JobOffsetTypeFromEarliest:
		err = kj.setOffsetWithPriority(earliest)
	case common.JobOffsetTypeFromLatest:
		err = kj.setOffsetWithPriority(latest)
	case common.JobOffsetTypeFromTimestamp:
		timestampOffsets, err1 := kj.offsetValue2TimestampOffset()
		fmt.Printf("Debug got timestamp offsets: %v\n", timestampOffsets)
		if nil != err1 {
			err = err1
			return
		}
		err = kj.setOffsetWithPriority(timestampOffsets)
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
// 1. force reset option is prior. if one of the force options is set, then use force option first
// 	1.1 if JobOffsetTypeFromEarliest is set, then use the earliest offset
// 	1.2 JobOffsetTypeFromLatest is same with 1.1
// 	1.3 if JobOffsetTypeFromTimestamp is set
// 		1.3.1 use timesatmp to find the next nearest offset:
// 			which is the first offset later than the input timestamp
// 		1.3.2 if can not find the next nearest offset:
// 			that means you want to read from future, and we will return the last offset of every partition
// 2. if a partition from kafka doesn't exist in historyOffset:
// 	then use the earliest offset in kafka
// 3. rule: no force , no gap:
// 	if a partition from kafka exists in historyOffset,
// 	the OffsetFromHistory must be within [EarliestOffsetFromKafka, LatestOffsetFromKafka], else an error is return
//  use the OffsetFromHistory
func (kj *KafkaJob) initKafkaReaderOffsets(dbOffsets map[int32]int64) (err error) {
	earliest, latest, err := kj.Reader.GetKafkaOffsets()
	if err != nil {
		return
	}
	gpss.Glogger.Debugf("earliest: %v", earliest)
	gpss.Glogger.Debugf("latest: %v", latest)
	if nil != kj.offset {
		err = kj.setOffsetByForce(earliest, latest)
	} else {
		err = kj.setOffsetWithoutForce(dbOffsets, earliest, latest)
	}
	gpss.Glogger.Debugf("offsets: %v", kj.Reader.Offsets)
	kj.Reader.metadataConsumer.Close() //TODO Is it suitable to close metadataConsumer here?
	// TODO when force reset, record reset history before batch
	return
}

// GetSchedule returns the current schedule
func (kj *KafkaJob) GetSchedule() *shared.ConfigSchedule {
	if nil == kj.config {
		return nil
	}
	return &kj.config.Schedule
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
	plogger, err := services.NewProgressLogger(&services.ProgressLoggerOption{ProgramName: logName, Dir: pdir})
	if nil != err {
		return
	}
	kj.plogger = plogger
	return
}

// progress_{jobname}_{jobid}
// the legnth of jobid is 8 characters at most
func (kj *KafkaJob) getProgressLogNameByJob() string {
	return composeProgressName(kj.name, kj.GetUniqueKey())
}

// progress log name related
const (
	proregssLogPrefix = "progress"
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
	plogName = append(plogName, proregssLogPrefix)
	plogName = append(plogName, jobName)
	plogName = append(plogName, id)
	return strings.Join(plogName, "_")
}
