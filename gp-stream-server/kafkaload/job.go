package kafkaload

import (
	"strconv"
	"sync"
	"time"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pkg/errors"
)

type BatchProgress struct {
	Partitions   []HistoryRecordV1
	InsertedRows int64
	RejectedRows int64
}

type Job struct {
	HistoryTable   string
	GpfdistAddress string
	BatchSize      int64
	Interval       int64

	DBConn       db.GPDBConnection
	CurrentBatch *Batch
	Reader       *KafkaReader
	Engine       *ExternalTableEngine
	Format       format.Format

	forceResetEarliest bool
	forceResetLatest   bool
	status             JobStatus
	Config             *kafkaconfig.Config
	gpfdistServer      gpfdist.Server
	g                  sync.WaitGroup
	ID                 string
	lock               sync.Mutex

	lastProgress   BatchProgress
	progressCond   *sync.Cond
	progressGuard  sync.RWMutex
	noReuse        bool
	randomExtTable bool
}

type JobStatus struct {
	Code       int
	ChangeTime time.Time
	ErrMsg     string
}

const (
	JobStopped  = iota
	JobRunning  = iota
	JobStopping = iota
	JobError    = iota
)
const (
	Immediately = iota
	EOF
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
	Stop(job *Job) bool
}

func setupDBConn(config *kafkaconfig.Config) db.GPDBConnection {
	conn, err := db.OpenDBConn(config.Database, config.User, config.Password, config.Host, config.Port)
	gplog.FatalOnError(err, "Failed to connect database")
	return conn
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
		job.DBConn.Close()
	}
	job.Reader.Close(Immediately)
	job.setStatus(JobError, msg)
	job.g.Done()
}

func (job *Job) setStatus(statusCode int, msg string) {
	job.status.Code = statusCode
	job.status.ErrMsg = msg
	job.status.ChangeTime = time.Now()
}

func (job *Job) RunBatch() int64 {
	job.CurrentBatch = NewBatch(job.Engine)
	job.CurrentBatch.Run()
	return job.CurrentBatch.rowsInserted
}

func (job *Job) ReadProgress() *BatchProgress {
	job.progressCond.L.Lock()
	defer job.progressCond.L.Unlock()
	if job.status.Code == JobStopped || job.status.Code == JobError {
		return nil
	}
	job.progressCond.Wait()
	gplog.Info("ReadProgress: %v, %v", job.status, job.lastProgress)
	p := &BatchProgress{
		Partitions:   make([]HistoryRecordV1, len(job.lastProgress.Partitions)),
		InsertedRows: job.lastProgress.InsertedRows,
		RejectedRows: job.lastProgress.RejectedRows,
	}
	copy(p.Partitions, job.lastProgress.Partitions)
	return p
}

func (job *Job) RecordBatchProgress(record []HistoryRecordV1, inserted int64, rejected int64) {
	job.progressGuard.Lock()
	defer job.progressGuard.Unlock()
	job.lastProgress.Partitions = record
	job.lastProgress.InsertedRows = inserted
	job.lastProgress.RejectedRows = rejected
	job.progressCond.Broadcast()
}

func (job *Job) RecordBatch() {
	//record beginning and ending offset
	var offset BatchOffset
	var records []HistoryRecordV1
	for _, worker := range job.Reader.Workers {
		offset.beginning = int64(worker.firstInsertOffset)
		offset.ending = int64(worker.nextInsertOffset)
		if offset.beginning <= offset.ending {
			job.CurrentBatch.RecordHistory(job.HistoryTable, historyTableVersion, job.Reader.Topic, offset, worker.partitionID)

			startTime, _ := time.Parse(PGTimestampFormat, job.CurrentBatch.startTime)
			endTime, _ := time.Parse(PGTimestampFormat, job.CurrentBatch.endTime)
			records = append(records, HistoryRecordV1{
				StartTime:   startTime,
				EndTime:     endTime,
				BeginOffset: offset.beginning,
				EndOffset:   offset.ending,
				PartitionID: worker.partitionID,
			})
		} else {
			gplog.Debug("Empty record for worker %d, offset[%d, %d]", worker.id, offset.beginning, offset.ending)
		}
	}

	rejected := job.Engine.GetRejected(job.CurrentBatch.startTime, job.CurrentBatch.endTime)

	job.RecordBatchProgress(records, job.CurrentBatch.rowsInserted, rejected)
}

func (job *Job) Start(jobStopCallback JobStopCallback) {
	defer job.g.Done()
	defer func() {
		var err error
		if r := recover(); r != nil {
			switch x := r.(type) {
			case string:
				err = errors.New(x)
			case error:
				err = x
			default:
				err = errors.Errorf("Unknown panic: %v", r)
			}
			//if the error doesn't come from kafkareader
			// we need to stop it.
			job.Reader.Close(Immediately)
			job.setStatus(JobError, err.Error())
			job.RecordBatchProgress(nil, 0, 0)
			gplog.Info("Job runs error:%v:%s", job.status.ErrMsg, job.ID)
		}

		job.Engine.Clean()

		//close db connection
		if job.DBConn != nil {
			job.DBConn.Close()
		}
		//wait kafka reader to stop
		<-job.Reader.DoneChan
		jobStopCallback.Stop(job)
	}()

	startTime, err := job.DBConn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get db time")
	rowsInserted := int64(0)
	batchNum := uint64(0)
	batchTask := NewBatchTask(job.Config, batchNum, job.DBConn)
	for {
		inserted := job.doJobBatch(batchNum)
		gplog.Debug("End batch %d: load %d rows", batchNum, inserted)
		rowsInserted += inserted
		if job.Reader.IsDone() {
			gplog.Debug("Job finish as kafka read worker finished\n")
			break
		}
		batchTask.ExecuteTaskOnBatchInterval(batchNum)
		batchNum++
	}

	batchTask.ExecuteTask(batchNum)
	endTime, err := job.DBConn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get db time")
	rowsRejected := job.Engine.GetRejected(startTime, endTime)
	gplog.Info("Job finished:%s\n", job.ID)
	job.setStatus(JobStopped, "")
	job.RecordBatchProgress(nil, rowsInserted, rowsRejected)

	offsets := make(map[int32]int64)
	for _, worker := range job.Reader.Workers {
		offsets[worker.partitionID] = int64(worker.nextInsertOffset) - 1
	}
	Report(job.Engine.TargetTable, rowsInserted, rowsRejected, job.Reader.Broker, job.Reader.Topic, offsets)
}

func (job *Job) doJobBatch(batchNum uint64) int64 {
	panicked := true
	gplog.Debug("Start batch %d", batchNum)
	defer func() {
		if panicked {
			job.Engine.Rollback()
		}
	}()

	job.Engine.Begin()
	job.Reader.Setup()
	inserted := job.RunBatch()
	job.RecordBatch()
	job.Engine.Commit()
	panicked = false
	return inserted
}

//DBConn and connection to kafka should be closed before return
func NewJob(config *kafkaconfig.Config, gpfdistAddress string, gpfdist gpfdist.Server, ID string) *Job {
	var job Job
	job.setStatus(JobStopped, "")
	job.progressCond = sync.NewCond(job.progressGuard.RLocker())
	job.BatchSize, _ = strconv.ParseInt(config.Kafka.Commit.MaxRow, 10, 64)
	job.Interval, _ = strconv.ParseInt(config.Kafka.Commit.Interval, 10, 64)
	job.Format = format.NewFormat(&config.Kafka.Input.Option)
	job.GpfdistAddress = gpfdistAddress
	job.Config = config
	job.gpfdistServer = gpfdist
	//New kafka reader
	pollTimeout, _ := strconv.ParseInt(config.Kafka.Poll.Timeout, 10, 64)
	kafkaPollBatchsize, _ := strconv.Atoi(config.Kafka.Poll.BatchSize)
	job.Reader = NewKafkaReader(config, job.Format, kafkaPollBatchsize, int(pollTimeout))
	job.ID = ID
	return &job
}

func (job *Job) InitJob(quitAtEOF bool, forceResetEarliest bool, forceResetLatest bool, noReuse bool, randomExtTable bool) {
	job.lock.Lock()
	defer job.lock.Unlock()
	job.g.Add(1)
	job.forceResetEarliest = forceResetEarliest
	job.forceResetLatest = forceResetLatest
	job.noReuse = noReuse
	config := job.Config

	job.DBConn = setupDBConn(config)
	job.randomExtTable = randomExtTable

	job.Engine = NewExternalTableEngine(job.DBConn, config, &JobConfig{
		GpfdistAddress: job.GpfdistAddress,
		Prefix:         gpkafkaPrefix,
		Format:         job.Format,
		RandomExtTable: randomExtTable,
		NoReuse:        noReuse,
	})
	htp := kafkaconfig.NewDefaultHistoryTableProvider()
	job.HistoryTable = createHistoryTable(config, job.DBConn, htp)
	throttleFlow := flow.NewThrottle(job.BatchSize, time.Duration(job.Interval)*time.Millisecond)
	job.gpfdistServer.AddFlow(gpkafkaPrefix, job.Engine.ExternalTable, throttleFlow)

	gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", job.ID, job.Reader.Broker, job.Reader.Topic,
		config.Host, config.Database, job.Engine.TargetTable)
	job.Reader.Init(quitAtEOF)
	job.initKafkaReaderOffsets()
	job.Reader.InitWorkers()
	job.Reader.SetFlow(throttleFlow)
	job.Reader.Start()
	job.setStatus(JobRunning, "")
}

func (job *Job) initKafkaReaderOffsets() {
	//fetch offsets from db
	dbOffsets := fetchPartition(job.Reader.Topic, job.HistoryTable, job.DBConn)

	//partition in dbOffsets can be of any order, even missing some partition
	//if it doen't have any message. Make a map using partition ID for
	//modification later.
	dbOffsetsMap := make(map[int32]*kafka.TopicPartition)
	for i := range dbOffsets {
		p := &dbOffsets[i]
		dbOffsetsMap[p.Partition] = p
	}

	earliest, latest := job.Reader.GetKafkaOffsets()
	gplog.Debug("earliest: %v", earliest)
	gplog.Debug("latest: %v", latest)
	// offsets is empty,fetch earliest offsets from kafka
	if len(dbOffsets) == 0 {
		gplog.Debug("Partition offset is earliest ")
		job.Reader.Offsets = earliest
	} else {
		for i, p := range earliest {
			partition, ok := dbOffsetsMap[p.Partition]
			if ok {
				expect := partition.Offset
				if expect < p.Offset {
					if job.forceResetEarliest {
						partition.Offset = earliest[i].Offset
					} else if job.forceResetLatest {
						partition.Offset = latest[i].Offset
					} else {
						gplog.FatalOnError(errors.Errorf("job:%s,Offset gap detected, last load offset is %v, but earliest available is %v", job.ID, expect, earliest), "")
					}
				}
			} else {
				gplog.Info("New partition detected: %v", p.Partition)
				dbOffsets = append(dbOffsets, p)
			}
		}
		job.Reader.Offsets = dbOffsets
	}
	if job.Reader.Offsets == nil || len(job.Reader.Offsets) == 0 {
		gplog.FatalOnError(errors.Errorf("Failed to get offset data for topic:%s", job.Reader.Topic), "")
	}
	gplog.Debug("offsets: %v", job.Reader.Offsets)
}

func (job *Job) Stop(mode int) JobStatus {
	job.lock.Lock()
	defer job.lock.Unlock()
	if job.status.Code == JobRunning {
		gplog.Debug("job is running , to stop it:%s", job.ID)
		job.Reader.Close(mode)
	}
	job.g.Wait()
	if job.status.Code == JobError {
		gplog.Info("Job failed %s:%s", job.status.ErrMsg, job.ID)
	}
	return job.status
}

func (job *Job) Wait() JobStatus {
	job.g.Wait()
	return job.status
}

func (job *Job) GetStatus() JobStatus {
	gplog.Debug("Job status:%d:%s", job.status.Code, job.ID)
	return job.status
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
		Filter:   config.Kafka.Output.Filter,
		Topic:    config.Kafka.Input.Source.Topic,
		Status:   &job.status,
	}
	return jobInfo
}
