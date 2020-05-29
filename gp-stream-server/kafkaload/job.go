package kafkaload

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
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
	BatchSize    int64
	Interval     int64
	DBConn       db.GPDBConnection
	CurrentBatch *Batch
	Reader       *KafkaReader
	Engine       engine.LoadEngine
	Format       format.Container
	offset       *jobOffsetOptions
	status       job.Status
	config       *kafkaconfig.Config

	useMeta bool

	flowManager flow.FlowManager

	g            sync.WaitGroup
	name         string
	lock         sync.Mutex
	statuslock   sync.Mutex
	historyStore HistoryStore
	progress     Progress

	serverConfig *common.Config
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

func (kj *KafkaJob) setStatus(statusCode int, msg string) {
	kj.statuslock.Lock()
	defer kj.statuslock.Unlock()
	kj.status.Code = statusCode
	kj.status.ErrMsg = msg
	kj.status.ChangeTime = time.Now()
}

func (kj *KafkaJob) getStatus() job.Status {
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

func (kj *KafkaJob) clean(jobStopCallback job.StopCallback) (err error) {
	defer func() {
		//wait kafka reader to stop

		<-kj.Reader.DoneChan
		jobStopCallback.Stop(kj)
	}()
	if kj.status.Code == job.JobError {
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
		if err != nil {
			cliErrMsg := err.Error()

			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = kj.DBConn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := exttable.GetErrorLogSQL(kj.Engine.GetEngineUniqueID(), startTime, endTime)
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)

			kj.setStatus(job.JobError, cliErrMsg)
			gplog.Error("Job %s failed: %v", kj.name, err)
			gplog.Error("%s", cliErrMsg)
		}
		kj.progress.EndProgress()

		err = kj.clean(jobStopCallback)
		if err != nil {
			gplog.Warn("Job %s clean failed: %v", kj.name, err)
		}
		kj.g.Done()
	}()

	startTime, err = kj.DBConn.GetDBTime()
	if err != nil {
		return
	}
	kj.Reader.Start()
	batchTask := NewBatchTask(kj.config, kj.CurrentBatch.GetBatchNum(), kj.DBConn)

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
			gplog.Debug("Data loading of job %s finished", kj.name)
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
	gplog.Info("Job finished: %s\n", kj.name)
	kj.setStatus(job.JobStopped, "")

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

// NewJob creates KafkaJob struct
func NewJob(config *kafkaconfig.Config, serverConfig *common.Config, fm flow.FlowManager, name string) (kj *KafkaJob, err error) {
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
	}
	kj.setStatus(job.JobStopped, "")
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
	kj.lock.Lock()
	defer kj.lock.Unlock()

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
			kj.setStatus(job.JobError, err.Error())
		} else {
			// Init success, add one to group to indicate it's running
			kj.g.Add(1)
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
	kj.Reader = NewKafkaReader(config, kj.Format, kj.name, kj.useMeta)
	kj.Engine, err = ext.NewExternalTableEngine(kj.DBConn, config,
		&ext.ExternalTableEngineConfig{
			GpfdistAddress: kj.serverConfig.GpfdistAddress(),
			GpfdistEncrypt: kj.serverConfig.GpfdistUseSSL(),
			Prefix:         gpkafkaPrefix,
			Format:         kj.Format,
			RandomExtTable: opts.RandomExtTable,
			NoReuse:        !kj.serverConfig.ReuseTables(),
			JobKey:         config.GetConfigKey(),

			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit.String(),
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

	gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", kj.name, kj.Reader.Broker, kj.Reader.Topic,
		config.DBConnection.Host, config.DBConnection.Database, kj.Engine.GetTargetTable())

	throttleFlow := flow.NewThrottle(kj.name, 0)
	if err = kj.Reader.Init(opts.QuitAtEOF); err != nil {
		return
	}
	if err = kj.initKafkaReaderOffsets(history.([]kafka.TopicPartition)); nil != err {
		return
	}
	if err = kj.Reader.InitWorkers(); err != nil {
		return
	}
	kj.historyStore.Init(kj.Reader.Offsets)
	//set flow for both reader and batch
	kj.Reader.SetFlow(throttleFlow)
	kj.CurrentBatch = NewBatch(kj.Engine, kj.BatchSize, time.Duration(kj.Interval)*time.Millisecond, kj.historyStore, throttleFlow)
	kj.setStatus(job.JobRunning, "")
	//setup gpfdist
	kj.flowManager.Add(gpkafkaPrefix, kj.Engine.GetEngineUniqueID(), kj.CurrentBatch)
	kj.progress = NewKafkaProgress(kj.historyStore, kj.Engine)
	return
}

func (kj *KafkaJob) Stop(mode int) job.Status {
	kj.lock.Lock()
	defer kj.lock.Unlock()
	kj.Reader.Close(mode)
	kj.g.Wait()
	status := kj.getStatus()
	if status.Code == job.JobError {
		gplog.Error("Job failed %s:%s", status.ErrMsg, kj.name)
	}
	return status
}

func (kj *KafkaJob) Wait() job.Status {
	kj.g.Wait()
	return kj.status
}

func (kj *KafkaJob) GetStatus() job.Status {
	status := kj.getStatus()
	gplog.Debug("Job status:%d:%s", status.Code, kj.name)
	return status
}

// GetInfo gets job info.
func (kj *KafkaJob) GetInfo() (info job.Info, err error) {
	defer func() { err = util.ErrWrap(err, "KafkaJob GetInfo failed") }()
	config := kj.config
	pb, err := common.JobConfig2SubmitJobRequest(jobconfig.NewJobConfig(config, nil))
	if nil != err {
		return
	}
	status, err := kj.status.PB()
	if nil != err {
		return
	}
	return job.Info{
		PB: &jobapi.JobInfo{
			Id:     kj.GetUniqueKey(),
			Name:   kj.name,
			Target: pb.Target,
			Source: pb.Source,
			Status: status,
		},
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
	offsetMap := make(map[int32]*kafka.TopicPartition)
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
	var resultMap = make(map[int32]*kafka.TopicPartition)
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

// GetSchedule returns the current schedule
func (kj *KafkaJob) GetSchedule() *shared.ConfigSchedule {
	if nil == kj.config {
		return nil
	}
	return &kj.config.Schedule
}
