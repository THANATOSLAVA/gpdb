package kafkaload

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

var (
	errorJobReaderIsNil       = errors.New("kj.Reader is nil")
	errorJobOffsetIsNil       = errors.New("kj.offset is nil")
	errOffsetsEmpty           = errors.New("offsets are empty")
	errEarliestLatestNotMatch = errors.New("kafka earliest and latest offset do not match")
	ErrOffsetGapDetected      = errors.New("offset gap detected")
	errJobProgressIsNil       = errors.New("job progress is nil")
)

const gpkafkaPrefix = "gpkafkaload"

type KafkaJob struct {
	GpfdistAddress string
	BatchSize      int64
	Interval       int64
	DBConn         db.GPDBConnection
	CurrentBatch   *Batch
	Reader         *KafkaReader
	Engine         LoadEngine
	Format         format.Format
	offset         *jobOffsetOptions
	status         JobStatus
	Config         *kafkaconfig.Config
	gpfdistServer  gpfdist.Server
	g              sync.WaitGroup
	ID             string
	lock           sync.Mutex
	statuslock     sync.Mutex
	historyStore   HistoryStore
	progress       Progress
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

type JobStatus struct {
	Code       int
	ChangeTime time.Time
	ErrMsg     string
}

const (
	JobUnSpecified = int(api.JobStatusCode_JOB_UNSPECIFIED)
	JobStopped     = int(api.JobStatusCode_JOB_STOPPED)
	JobRunning     = int(api.JobStatusCode_JOB_RUNNING)
	JobStopping    = int(api.JobStatusCode_JOB_STOPPING)
	JobError       = int(api.JobStatusCode_JOB_ERROR)
)

var (
	JobStoppedMsg = api.JobStatusCode_JOB_STOPPED.String()
	JobRunningMsg = api.JobStatusCode_JOB_RUNNING.String()
	JobErrorMsg   = api.JobStatusCode_JOB_ERROR.String()
)

type JobInfo struct {
	ID       string
	Host     string
	Port     int32
	User     string
	Database string
	Schema   string
	Table    string
	Filter   string
	Topic    string
	Status   *JobStatus
}

type JobStopCallback interface {
	Stop(kj *KafkaJob)
}

// TODO should return struct, but not interface
func setupDBConn(config *kafkaconfig.Config) (conn db.GPDBConnection, err error) {
	defer func() { err = util.ErrWrap(err, "setupDBConn failed to connect to database") }()
	conn, err = db.OpenDBConn(config.Database, config.User, config.Password, config.Host, config.Port)
	return
}
func isTargetColumn(name string, columns []db.ColumnType) bool {
	if name == KeywordIgnored {
		return true
	}
	found := false
	for _, col := range columns {
		if name == col.Name() {
			found = true
			break
		}
	}
	return found
}

func (kj *KafkaJob) Cleanup(msg string) {
	if kj.DBConn != nil {
		// TODO handle err, maybe not needed?
		var _ = kj.DBConn.Close()
	}
	kj.Reader.Close(Immediately)
	kj.setStatus(JobError, msg)
	kj.g.Done()
}

func (kj *KafkaJob) setStatus(statusCode int, msg string) {
	kj.statuslock.Lock()
	defer kj.statuslock.Unlock()
	kj.status.Code = statusCode
	kj.status.ErrMsg = msg
	kj.status.ChangeTime = time.Now()
}

func (kj *KafkaJob) getStatus() JobStatus {
	kj.statuslock.Lock()
	defer kj.statuslock.Unlock()
	return kj.status
}

// ReadProgress will block until the progress is end or a new batch is finished.
// It will close the stream if the progress is end or the job is not running.
// Every time call the function should new a independent stream and pass it.
func (kj *KafkaJob) ReadProgress(ctx context.Context, stream chan<- *BatchProgress) error {
	if nil == kj.progress {
		close(stream)
		return errJobProgressIsNil
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				close(stream)
				return
			default:
				lastProgress := kj.progress.ReadProgress()
				if nil == lastProgress {
					close(stream)
					return
				}
				stream <- lastProgress
			}
		}
	}()
	return nil
}

func (kj *KafkaJob) clean(jobStopCallback JobStopCallback) (err error) {
	defer func() {
		//wait kafka reader to stop

		<-kj.Reader.DoneChan
		jobStopCallback.Stop(kj)
	}()
	if kj.status.Code == JobError {
		kj.Reader.Close(Immediately)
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

func (kj *KafkaJob) Start(jobStopCallback JobStopCallback) {
	var startTime, endTime string
	var err error
	defer func() {
		if err != nil {
			cliErrMsg := err.Error()

			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = kj.DBConn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := exttable.GetErrorLogSQL(kj.Engine.GetEngineUniqueID(), startTime, endTime)
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)

			kj.setStatus(JobError, cliErrMsg)
			gplog.Info("Job: %v with sql: %s runs error:%+v", kj.ID, sql, err)
		}
		kj.progress.EndProgress()

		err = kj.clean(jobStopCallback)
		if err != nil {
			gplog.Warn("job clean failed: %v", err)
		}
		kj.g.Done()
	}()

	startTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}
	kj.Reader.Start()
	batchTask := NewBatchTask(kj.Config, kj.CurrentBatch.GetBatchNum(), kj.DBConn)

	var rowsInserted, inserted int64
	for {
		inserted, err = kj.doJobBatch()
		if err != nil {
			return
		}
		rowsInserted += inserted
		//batch task should be done in batch.go
		err = batchTask.ExecuteTaskOnBatchInterval(kj.CurrentBatch.GetBatchNum())
		if err != nil {
			return
		}

		//If there are more data in the channel to process
		if kj.CurrentBatch.IsDrained() {
			gplog.Debug("Job finish as no more data to process\n")
			break
		}
	}

	err = batchTask.ExecuteTask(kj.CurrentBatch.GetBatchNum())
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
	gplog.Info("Job finished:%s\n", kj.ID)
	kj.setStatus(JobStopped, "")

	Report(kj.Engine.GetTargetTable(), rowsInserted, rowsRejected, kj.progress)
}

func (kj *KafkaJob) doJobBatch() (inserted int64, err error) {
	err = kj.CurrentBatch.Run()
	if err != nil {
		return
	}
	err = kj.progress.RecordProgressForBatch(kj.CurrentBatch.GetStartTime(), kj.CurrentBatch.GetEndTime(), kj.CurrentBatch.GetInsertedRows())
	if err != nil {
		return
	}
	inserted = kj.CurrentBatch.GetInsertedRows()
	return
}

//DBConn and connection to kafka should be closed before return
func NewJob(config *kafkaconfig.Config, gpfdistAddress string, gpfdist gpfdist.Server, ID string) (kj *KafkaJob, err error) {
	var jobFmt format.Format
	jobFmt, err = format.NewFormat(&config.Kafka.Input.Option)
	if err != nil {
		return
	}
	kj = &KafkaJob{
		BatchSize:      config.Kafka.Commit.MaxRow,
		Interval:       config.Kafka.Commit.Interval,
		Format:         jobFmt,
		GpfdistAddress: gpfdistAddress,
		Config:         config,
		gpfdistServer:  gpfdist,
		ID:             ID,
	}
	kj.setStatus(JobStopped, "")
	return
}

// JobInitOptions represent options for job init
type JobInitOptions struct {
	QuitAtEOF      bool
	NoReuse        bool
	RandomExtTable bool
	OffsetType     int
	OffsetValue    string
}

// InitJob complete a job object with some customizations from cli command
func (kj *KafkaJob) InitJob(opts *JobInitOptions) (err error) {
	defer func() { err = util.ErrWrap(err, "InitJob") }()
	kj.lock.Lock()
	defer kj.lock.Unlock()
	kj.g.Add(1)
	kj.offset, err = newJobOffsetOptions(opts.OffsetType, opts.OffsetValue)
	if nil != err {
		return
	}
	config := kj.Config
	if kj.DBConn, err = setupDBConn(config); nil != err {
		return
	}

	kj.Reader = NewKafkaReader(config, kj.Format, kj.ID)
	kj.Engine, err = NewExternalTableEngine(kj.DBConn, config, &JobConfig{
		GpfdistAddress: kj.GpfdistAddress,
		Prefix:         gpkafkaPrefix,
		Format:         kj.Format,
		RandomExtTable: opts.RandomExtTable,
		NoReuse:        opts.NoReuse,
	})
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

	gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", kj.ID, kj.Reader.Broker, kj.Reader.Topic,
		config.Host, config.Database, kj.Engine.GetTargetTable())

	throttleFlow := flow.NewThrottle(kj.ID, 0)
	if err = kj.Reader.Init(opts.QuitAtEOF); err != nil {
		return
	}
	if err = kj.initKafkaReaderOffsets(history.([]kafka.TopicPartition)); nil != err {
		return
	}
	if err = kj.Reader.initWorkers(); err != nil {
		return
	}
	kj.historyStore.Init(kj.Reader.Offsets)
	//set flow for both reader and batch
	kj.Reader.SetFlow(throttleFlow)
	kj.CurrentBatch = NewBatch(kj.Engine, kj.BatchSize, time.Duration(kj.Interval)*time.Millisecond, kj.historyStore, throttleFlow)
	kj.setStatus(JobRunning, "")
	//setup gpfdist
	kj.gpfdistServer.AddFlow(gpkafkaPrefix, kj.Engine.GetEngineUniqueID(), kj.CurrentBatch)
	kj.progress = NewKafkaProgress(kj.historyStore, kj.Engine)
	return
}

func (kj *KafkaJob) Stop(mode int) JobStatus {
	kj.lock.Lock()
	defer kj.lock.Unlock()
	kj.Reader.Close(mode)
	kj.g.Wait()
	status := kj.getStatus()
	if status.Code == JobError {
		gplog.Info("Job failed %s:%s", status.ErrMsg, kj.ID)
	}
	return status
}

func (kj *KafkaJob) Wait() JobStatus {
	kj.g.Wait()
	return kj.status
}

func (kj *KafkaJob) GetStatus() JobStatus {
	status := kj.getStatus()
	gplog.Debug("Job status:%d:%s", status.Code, kj.ID)
	return status
}

func (kj *KafkaJob) GetInfo() *JobInfo {
	config := kj.Config
	jobInfo := &JobInfo{
		ID:       kj.ID,
		Host:     config.Host,
		Port:     int32(config.Port),
		User:     config.User,
		Database: config.Database,
		Schema:   config.Kafka.Output.Schema,
		Table:    config.Kafka.Output.Table,
		Filter:   config.Kafka.Input.Filter,
		Topic:    config.Kafka.Input.Source.Topic,
		Status:   &kj.status,
	}
	return jobInfo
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
func (kj *KafkaJob) setOffsetWithPriority(offsets ...[]kafka.TopicPartition) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithPriority") }()
	count := len(offsets)
	if 0 == count {
		err = errOffsetsEmpty
		return
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	var resultMap = kj.offsetSlice2Map(offsets[0])
	for i := 1; i < count; i++ {
		current := offsets[i]
		for j, p := range current {
			key := p.Partition
			if _, ok := resultMap[key]; !ok {
				resultMap[key] = &current[j]
			}
		}
	}
	result := kj.offsetMap2Slice(resultMap)
	if 0 == len(result) {
		err = errors.New("offsets is empty")
	}
	kj.Reader.Offsets = result
	return
}

func (kj *KafkaJob) offsetMap2Slice(offsetMap map[int32]*kafka.TopicPartition) (offsets []kafka.TopicPartition) {
	offsets = make([]kafka.TopicPartition, len(offsetMap))
	var i int
	for _, v := range offsetMap {
		offsets[i] = *v
		i++
	}
	return
}

func (kj *KafkaJob) offsetSlice2Map(offsets []kafka.TopicPartition) map[int32]*kafka.TopicPartition {
	offsetMap := make(map[int32]*kafka.TopicPartition, 0)
	for i, v := range offsets {
		offsetMap[v.Partition] = &offsets[i]
	}
	return offsetMap
}

// default earliest, if it exists in dbOffsets, verify offset range within [earliest, latest]
// if not exists in dbOffsets, then use it
func (kj *KafkaJob) setOffsetWithoutForce(dbOffsets, earliest, latest []kafka.TopicPartition) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithoutForce") }()
	dbMap := kj.offsetSlice2Map(dbOffsets)
	earliestMap := kj.offsetSlice2Map(earliest)
	latestMap := kj.offsetSlice2Map(latest)
	var resultMap = make(map[int32]*kafka.TopicPartition, 0)
	for partitionID, earliestOffset := range earliestMap {
		dbPartition, ok := dbMap[partitionID]
		if !ok {
			resultMap[partitionID] = earliestMap[partitionID]
			continue
		}
		// replace with db
		resultMap[partitionID] = dbPartition
		latestOffset, ok2 := latestMap[partitionID]
		if !ok2 {
			err = errEarliestLatestNotMatch
			return
		}
		within, err1 := util.IsWithinRangeInt64(int64(dbPartition.Offset), int64(earliestOffset.Offset), int64(latestOffset.Offset))
		if nil != err1 {
			err = err1
			return
		}
		// no force, no gap
		if !within {
			err = util.ErrWrapf(ErrOffsetGapDetected, "history partition %v offset: %v  out of range [%v, %v]", earliestOffset.Partition, dbPartition.Offset, earliestOffset.Offset, latestOffset.Offset)
			return
		}
	}
	if err = kj.readerIsNil(); nil != err {
		return
	}
	kj.Reader.Offsets = kj.offsetMap2Slice(resultMap)
	if 0 == len(kj.Reader.Offsets) {
		err = errOffsetsEmpty
	}
	return
}

func (kj *KafkaJob) setOffsetByForce(earliest, latest []kafka.TopicPartition) (err error) {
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

func (kj *KafkaJob) offsetValue2TimestampOffset() (timestampOffsets []kafka.TopicPartition, err error) {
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
	timestampOffsets, err = kj.Reader.OffsetsForTimes(tmsp)
	if nil != err {
		err = errors.Wrapf(err, "fail to get offfset from timestamp: %v", tmsp)
	}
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
func (kj *KafkaJob) initKafkaReaderOffsets(dbOffsets []kafka.TopicPartition) (err error) {
	earliest, latest, err := kj.Reader.GetKafkaOffsets()
	if err != nil {
		return
	}
	gplog.Debug("earliest: %v", earliest)
	gplog.Debug("latest: %v", latest)
	if nil != kj.offset {
		err = kj.setOffsetByForce(earliest, latest)
	} else {
		err = kj.setOffsetWithoutForce(dbOffsets, earliest, latest)
	}
	gplog.Debug("offsets: %v", kj.Reader.Offsets)
	kj.Reader.metadataConsumer.Close() //TODO Is it suitable to close metadataConsumer here?
	// TODO when force reset, record reset history before batch
	return
}
