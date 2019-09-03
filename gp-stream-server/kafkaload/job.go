package kafkaload

import (
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pkg/errors"
)

const gpkafkaPrefix = "gpkafkaload"

type Job struct {
	GpfdistAddress string
	BatchSize      int64
	Interval       int64

	DBConn       db.GPDBConnection
	CurrentBatch *Batch
	Reader       *KafkaReader
	Engine       *ExternalTableEngine
	Format       format.Format

	status        JobStatus
	Config        *kafkaconfig.Config
	gpfdistServer gpfdist.Server
	g             sync.WaitGroup
	ID            string
	lock          sync.Mutex

	noReuse        bool
	randomExtTable bool
	historyStore   HistoryStore
	progress       Progress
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

func (job *Job) ReadProgress() *BatchProgress {
	if job.status.Code == JobStopped || job.status.Code == JobError {
		return nil
	}
	lastProgress := job.progress.ReadProgress()
	return lastProgress.(*BatchProgress)
}

func (job *Job) clean(jobStopCallback JobStopCallback) {
	defer func() {
		if r := recover(); r != nil {
			gplog.Debug("Clean job failed:%v", r)
		}
	}()
	if job.status.Code == JobError {

		job.Reader.Close(Immediately)
		job.progress.EndProgress()
	}

	job.Engine.Clean()
	job.CurrentBatch.Clean()

	//close db connection
	if job.DBConn != nil {
		job.DBConn.Close()
	}
	//wait kafka reader to stop
	<-job.Reader.DoneChan
	jobStopCallback.Stop(job)
}

func (job *Job) Start(jobStopCallback JobStopCallback) {
	defer job.g.Done()
	var startTime, endTime string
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
			cliErrMsg := err.Error()
			endTime, _ = job.DBConn.GetDBTime()
			sql := exttable.GetErrorLogSQL(job.Engine.ExternalTable, startTime, endTime)
			cliErrMsg += fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			job.setStatus(JobError, cliErrMsg)
			gplog.Info("Job runs error:%v:%s", job.status.ErrMsg, job.ID)
		}
		job.clean(jobStopCallback)
	}()

	startTime, err := job.DBConn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get db time")
	job.Reader.Start()
	rowsInserted := int64(0)
	batchTask := NewBatchTask(job.Config, job.CurrentBatch.GetBatchNum(), job.DBConn)
	for {
		inserted := job.doJobBatch()
		rowsInserted += inserted
		//batch task should be done in batch.go
		batchTask.ExecuteTaskOnBatchInterval(job.CurrentBatch.GetBatchNum())
		if job.Reader.IsDone() {
			gplog.Debug("Job finish as kafka read worker finished\n")
			break
		}
	}

	batchTask.ExecuteTask(job.CurrentBatch.GetBatchNum())
	endTime, err = job.DBConn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get db time")
	rowsRejected := job.Engine.GetRejected(startTime, endTime)
	gplog.Info("Job finished:%s\n", job.ID)
	job.setStatus(JobStopped, "")
	job.progress.EndProgress()

	Report(job.Engine.TargetTable, rowsInserted, rowsRejected, job.progress)
}

func (job *Job) doJobBatch() int64 {
	job.CurrentBatch.Run()
	job.progress.RecordProgressForBatch(job.CurrentBatch.GetStartTime(), job.CurrentBatch.GetEndTime(), job.CurrentBatch.GetInsertedRows())
	return job.CurrentBatch.GetInsertedRows()
}

//DBConn and connection to kafka should be closed before return
func NewJob(config *kafkaconfig.Config, gpfdistAddress string, gpfdist gpfdist.Server, ID string) *Job {
	var job Job
	job.setStatus(JobStopped, "")
	job.BatchSize, _ = strconv.ParseInt(config.Kafka.Commit.MaxRow, 10, 64)
	job.Interval, _ = strconv.ParseInt(config.Kafka.Commit.Interval, 10, 64)
	job.Format = format.NewFormat(&config.Kafka.Input.Option)
	job.GpfdistAddress = gpfdistAddress
	job.Config = config
	job.gpfdistServer = gpfdist
	job.ID = ID
	job.Reader = NewKafkaReader(config, job.Format, job.ID)
	return &job
}

func (job *Job) InitJob(quitAtEOF bool, forceResetEarliest bool, forceResetLatest bool, noReuse bool, randomExtTable bool) {
	job.lock.Lock()
	defer job.lock.Unlock()
	job.g.Add(1)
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

	job.historyStore = NewKafkaMetaStore(config, job.DBConn)
	history := job.historyStore.LoadHistory()
	//topic and offset
	//gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", job.ID, job.Reader.Broker, job.Reader.Topic,
	//	config.Host, config.Database, job.Engine.TargetTable)
	//New kafka reader

	job.Reader.Init(quitAtEOF, forceResetEarliest, forceResetLatest, history)
	job.historyStore.Init(job.Reader.Offsets)
	job.CurrentBatch = NewBatch(job.Engine, job.BatchSize, time.Duration(job.Interval)*time.Millisecond, job.historyStore)
	//set flow for both reader and batch
	throttleFlow := flow.NewThrottle(job.ID)
	job.Reader.SetFlow(throttleFlow)
	job.CurrentBatch.SetFlow(throttleFlow)
	job.setStatus(JobRunning, "")
	//setup gpfdist
	job.gpfdistServer.AddFlow(gpkafkaPrefix, job.Engine.ExternalTable, job.CurrentBatch)
	job.progress = NewProgressImpl(job.historyStore, job.Engine)
}

func (job *Job) Stop(mode int) JobStatus {
	job.lock.Lock()
	defer job.lock.Unlock()
	if job.status.Code == JobRunning {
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
		Filter:   config.Kafka.Input.Filter,
		Topic:    config.Kafka.Input.Source.Topic,
		Status:   &job.status,
	}
	return jobInfo
}
