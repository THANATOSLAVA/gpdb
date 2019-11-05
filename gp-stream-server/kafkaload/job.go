package kafkaload

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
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

// JobOffsetType
const (
	// JobOffsetTypeNothing means no force offset
	JobOffsetTypeNothing = iota
	// JobOffsetTypeFromEarliest  means reset offset from earliest history
	JobOffsetTypeFromEarliest
	// JobOffsetTypeFromLatest means reset offset from latest history
	JobOffsetTypeFromLatest
	// JobOffsetTypeFromTimestamp means reset from a specific timesatmp that it can be tranformed to a offset which is accepted by the Reader
	JobOffsetTypeFromTimestamp
)

var (
	errorJobReaderIsNil       = errors.New("job.Reader is nil")
	errorJobOffsetIsNil       = errors.New("job.offset is nil")
	errOffsetsEmpty           = errors.New("offsets are empty")
	errEarliestLatestNotMatch = errors.New("kafka earliest and latest offset do not match")
	ErrOffsetGapDetected      = errors.New("offset gap detected")
)

const gpkafkaPrefix = "gpkafkaload"

type Job struct {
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
	case JobOffsetTypeFromEarliest, JobOffsetTypeFromLatest, JobOffsetTypeFromTimestamp:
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
	JobStopped = iota
	JobRunning
	JobStopping
	JobError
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
	Stop(job *Job)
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

func (job *Job) Cleanup(msg string) {
	if job.DBConn != nil {
		// TODO handle err, maybe not needed?
		var _ = job.DBConn.Close()
	}
	job.Reader.Close(Immediately)
	job.setStatus(JobError, msg)
	job.g.Done()
}

func (job *Job) setStatus(statusCode int, msg string) {
	job.statuslock.Lock()
	defer job.statuslock.Unlock()
	job.status.Code = statusCode
	job.status.ErrMsg = msg
	job.status.ChangeTime = time.Now()
}

func (job *Job) getStatus() JobStatus {
	job.statuslock.Lock()
	defer job.statuslock.Unlock()
	return job.status
}

func (job *Job) ReadProgress() *BatchProgress {
	if job.progress == nil {
		return nil
	}
	lastProgress := job.progress.ReadProgress()
	if lastProgress == nil {
		return nil
	}
	return lastProgress.(*BatchProgress)
}

func (job *Job) clean(jobStopCallback JobStopCallback) (err error) {
	defer func() {
		//wait kafka reader to stop

		<-job.Reader.DoneChan
		jobStopCallback.Stop(job)
	}()
	if job.status.Code == JobError {
		job.Reader.Close(Immediately)
		job.progress.EndProgress()
	}

	err = job.Engine.Clean()
	if err != nil {
		return
	}

	//close db connection
	if job.DBConn != nil {
		err = job.DBConn.Close()
	}
	return
}

func (job *Job) Start(jobStopCallback JobStopCallback) {
	var startTime, endTime string
	var err error
	defer func() {
		if err != nil {
			cliErrMsg := err.Error()

			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = job.DBConn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := exttable.GetErrorLogSQL(job.Engine.GetEngineUniqueID(), startTime, endTime)
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)

			job.setStatus(JobError, cliErrMsg)
			gplog.Info("Job runs error:%v:%s", job.status.ErrMsg, job.ID)
		}
		job.progress.EndProgress()

		err = job.clean(jobStopCallback)
		if err != nil {
			gplog.Warn("job clean failed: %v", err)
		}
		job.g.Done()
	}()

	startTime, err = job.DBConn.GetDBTime()
	if err != nil {
		return
	}
	job.Reader.Start()
	batchTask := NewBatchTask(job.Config, job.CurrentBatch.GetBatchNum(), job.DBConn)

	var rowsInserted, inserted int64
	for {
		inserted, err = job.doJobBatch()
		if err != nil {
			return
		}
		rowsInserted += inserted
		//batch task should be done in batch.go
		err = batchTask.ExecuteTaskOnBatchInterval(job.CurrentBatch.GetBatchNum())
		if err != nil {
			return
		}

		//If there are more data in the channel to process
		if job.CurrentBatch.IsDrained() {
			gplog.Debug("Job finish as no more data to process\n")
			break
		}
	}

	err = batchTask.ExecuteTask(job.CurrentBatch.GetBatchNum())
	if err != nil {
		return
	}

	endTime, err = job.DBConn.GetDBTime()
	if err != nil {
		return
	}

	rowsRejected, err := job.Engine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	gplog.Info("Job finished:%s\n", job.ID)
	job.setStatus(JobStopped, "")

	Report(job.Engine.GetTargetTable(), rowsInserted, rowsRejected, job.progress)
}

func (job *Job) doJobBatch() (inserted int64, err error) {
	err = job.CurrentBatch.Run()
	if err != nil {
		return
	}
	err = job.progress.RecordProgressForBatch(job.CurrentBatch.GetStartTime(), job.CurrentBatch.GetEndTime(), job.CurrentBatch.GetInsertedRows())
	if err != nil {
		return
	}
	inserted = job.CurrentBatch.GetInsertedRows()
	return
}

//DBConn and connection to kafka should be closed before return
func NewJob(config *kafkaconfig.Config, gpfdistAddress string, gpfdist gpfdist.Server, ID string) *Job {
	var job Job
	job.setStatus(JobStopped, "")
	job.BatchSize = config.Kafka.Commit.MaxRow
	job.Interval = config.Kafka.Commit.Interval
	job.Format = format.NewFormat(&config.Kafka.Input.Option)
	job.GpfdistAddress = gpfdistAddress
	job.Config = config
	job.gpfdistServer = gpfdist
	job.ID = ID
	return &job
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
func (job *Job) InitJob(opts *JobInitOptions) (err error) {
	defer func() { err = util.ErrWrap(err, "InitJob") }()
	job.lock.Lock()
	defer job.lock.Unlock()
	job.g.Add(1)
	job.offset, err = newJobOffsetOptions(opts.OffsetType, opts.OffsetValue)
	if nil != err {
		return
	}
	config := job.Config
	if job.DBConn, err = setupDBConn(config); nil != err {
		return
	}

	job.Reader = NewKafkaReader(config, job.Format, job.ID)
	job.Engine, err = NewExternalTableEngine(job.DBConn, config, &JobConfig{
		GpfdistAddress: job.GpfdistAddress,
		Prefix:         gpkafkaPrefix,
		Format:         job.Format,
		RandomExtTable: opts.RandomExtTable,
		NoReuse:        opts.NoReuse,
	})
	if err != nil {
		return
	}
	if err = job.DBConn.CreateExtension("gpss"); nil != err {
		return
	}

	job.historyStore, err = NewKafkaMetaStore(config, job.DBConn)
	if err != nil {
		return
	}
	history, err := job.historyStore.LoadHistory()
	if err != nil {
		return
	}

	gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", job.ID, job.Reader.Broker, job.Reader.Topic,
		config.Host, config.Database, job.Engine.GetTargetTable())

	throttleFlow := flow.NewThrottle(job.ID, 0)
	if err = job.Reader.Init(opts.QuitAtEOF); err != nil {
		return
	}
	if err = job.initKafkaReaderOffsets(history.([]kafka.TopicPartition)); nil != err {
		return
	}
	if err = job.Reader.initWorkers(); err != nil {
		return
	}
	job.historyStore.Init(job.Reader.Offsets)
	//set flow for both reader and batch
	job.Reader.SetFlow(throttleFlow)
	job.CurrentBatch = NewBatch(job.Engine, job.BatchSize, time.Duration(job.Interval)*time.Millisecond, job.historyStore, throttleFlow)
	job.setStatus(JobRunning, "")
	//setup gpfdist
	job.gpfdistServer.AddFlow(gpkafkaPrefix, job.Engine.GetEngineUniqueID(), job.CurrentBatch)
	job.progress = NewProgressImpl(job.historyStore, job.Engine)
	return
}

func (job *Job) Stop(mode int) JobStatus {
	job.lock.Lock()
	defer job.lock.Unlock()
	job.Reader.Close(mode)
	job.g.Wait()
	status := job.getStatus()
	if status.Code == JobError {
		gplog.Info("Job failed %s:%s", status.ErrMsg, job.ID)
	}
	return status
}

func (job *Job) Wait() JobStatus {
	job.g.Wait()
	return job.status
}

func (job *Job) GetStatus() JobStatus {
	status := job.getStatus()
	gplog.Debug("Job status:%d:%s", status.Code, job.ID)
	return status
}

func (job *Job) GetInfo() *JobInfo {
	config := job.Config
	jobInfo := &JobInfo{
		ID:       job.ID,
		Host:     config.Host,
		Port:     int32(config.Port),
		User:     config.User,
		Database: config.Database,
		Schema:   config.Kafka.Output.Schema,
		Table:    config.Kafka.Output.Table,
		Filter:   config.Kafka.Input.Filter,
		Topic:    config.Kafka.Input.Source.Topic,
		Status:   &job.status,
	}
	return jobInfo
}

// readerIsNil checks job.reader is nil, if true, an error is return
func (job *Job) readerIsNil() (err error) {
	if nil == job.Reader {
		err = errorJobReaderIsNil
	}
	return
}

// offsetIsNil checks job.offset is nil, if true, an error is return
func (job *Job) offsetIsNil() (err error) {
	if nil == job.offset {
		err = errorJobOffsetIsNil
	}
	return
}

// setOffsetWithPriority set job.reader offset with priority by params order
// set offset by current param, if find a new offset which doesn't exist in previous level, then use it
func (job *Job) setOffsetWithPriority(offsets ...[]kafka.TopicPartition) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithPriority") }()
	count := len(offsets)
	if 0 == count {
		err = errOffsetsEmpty
		return
	}
	if err = job.readerIsNil(); nil != err {
		return
	}
	var resultMap = job.offsetSlice2Map(offsets[0])
	for i := 1; i < count; i++ {
		current := offsets[i]
		for j, p := range current {
			key := p.Partition
			if _, ok := resultMap[key]; !ok {
				resultMap[key] = &current[j]
			}
		}
	}
	result := job.offsetMap2Slice(resultMap)
	if 0 == len(result) {
		err = errors.New("offsets is empty")
	}
	job.Reader.Offsets = result
	return
}

func (job *Job) offsetMap2Slice(offsetMap map[int32]*kafka.TopicPartition) (offsets []kafka.TopicPartition) {
	offsets = make([]kafka.TopicPartition, len(offsetMap))
	var i int
	for _, v := range offsetMap {
		offsets[i] = *v
		i++
	}
	return
}

func (job *Job) offsetSlice2Map(offsets []kafka.TopicPartition) map[int32]*kafka.TopicPartition {
	offsetMap := make(map[int32]*kafka.TopicPartition, 0)
	for i, v := range offsets {
		offsetMap[v.Partition] = &offsets[i]
	}
	return offsetMap
}

// default earliest, if it exists in dbOffsets, verify offset range within [earliest, latest]
// if not exists in dbOffsets, then use it
func (job *Job) setOffsetWithoutForce(dbOffsets, earliest, latest []kafka.TopicPartition) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetWithoutForce") }()
	dbMap := job.offsetSlice2Map(dbOffsets)
	earliestMap := job.offsetSlice2Map(earliest)
	latestMap := job.offsetSlice2Map(latest)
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
	if err = job.readerIsNil(); nil != err {
		return
	}
	job.Reader.Offsets = job.offsetMap2Slice(resultMap)
	if 0 == len(job.Reader.Offsets) {
		err = errOffsetsEmpty
	}
	return
}

func (job *Job) setOffsetByForce(earliest, latest []kafka.TopicPartition) (err error) {
	defer func() { err = util.ErrWrap(err, "setOffsetByForce") }()
	if err = job.offsetIsNil(); nil != err {
		return
	}
	switch job.offset.typ {
	case JobOffsetTypeFromEarliest:
		err = job.setOffsetWithPriority(earliest)
	case JobOffsetTypeFromLatest:
		err = job.setOffsetWithPriority(latest)
	case JobOffsetTypeFromTimestamp:
		timestampOffsets, err1 := job.offsetValue2TimestampOffset()
		fmt.Printf("Debug got timestamp offsets: %v\n", timestampOffsets)
		if nil != err1 {
			err = err1
			return
		}
		err = job.setOffsetWithPriority(timestampOffsets)
	}
	return
}

func (job *Job) offsetValue2TimestampOffset() (timestampOffsets []kafka.TopicPartition, err error) {
	defer func() { err = util.ErrWrap(err, "offsetValue2TimestampOffset") }()
	if err = job.offsetIsNil(); nil != err {
		return
	}
	tmsp, err := strconv.ParseInt(job.offset.val, 10, 64)
	if nil != err {
		err = errors.Wrapf(err, "fail to convert input force reset val: %v to timestamp", job.offset.val)
		return
	}
	if err = job.readerIsNil(); nil != err {
		return
	}
	timestampOffsets, err = job.Reader.OffsetsForTimes(tmsp)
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
func (job *Job) initKafkaReaderOffsets(dbOffsets []kafka.TopicPartition) (err error) {
	earliest, latest, err := job.Reader.GetKafkaOffsets()
	if err != nil {
		return
	}
	gplog.Debug("earliest: %v", earliest)
	gplog.Debug("latest: %v", latest)
	if nil != job.offset {
		err = job.setOffsetByForce(earliest, latest)
	} else {
		err = job.setOffsetWithoutForce(dbOffsets, earliest, latest)
	}
	gplog.Debug("offsets: %v", job.Reader.Offsets)
	job.Reader.metadataConsumer.Close() //TODO Is it suitable to close metadataConsumer here?
	// TODO when force reset, record reset history before batch
	return
}
