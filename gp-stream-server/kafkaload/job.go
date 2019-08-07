package kafkaload

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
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
	TargetTable      string
	ExternalTable    string
	ExtColumnList    string
	TargetColumnList string
	HistoryTable     string
	GpfdistAddress   string
	GpkafkaPrefix    string
	BatchSize        int64
	Interval         int64

	DBConn       db.GPDBConnection
	Flow         flow.ThrottleFlow
	CurrentBatch *Batch
	Reader       *KafkaReader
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

func getTableElementList(config *kafkaconfig.Config) string {
	count := len(config.Kafka.Input.Option.Columns)
	if count == 0 {
		return ""
	}
	ignored := 0
	columns := make([]string, count)
	for i, c := range config.Kafka.Input.Option.Columns {

		// serial will create additional tables,
		// replace with int instead.
		t := strings.ToLower(c.Type)
		if t == "serial" {
			t = "int"
		} else if t == "bigserial" {
			t = "bigint"
		}
		if c.Name == KeywordIgnored {
			ignored++

			columns[i] = fmt.Sprintf("%s%v %s", KeywordIgnored, ignored, t)
		} else {
			columns[i] = c.Name + " " + t
		}
	}
	return strings.Join(columns, ", ")
}

func getColumnList(config *kafkaconfig.Config) (target string, ext string) {
	inputCount := len(config.Kafka.Input.Option.Columns)
	outputCount := len(config.Kafka.Output.Mapping)
	if inputCount == 0 && outputCount == 0 {
		return "", "*"
	}

	targetColumns := make([]string, 0)
	extColumns := make([]string, 0)
	validCount := 0
	if outputCount > 0 {
		for _, c := range config.Kafka.Output.Mapping {
			targetColumns = append(targetColumns, c.Name)
			extColumns = append(extColumns, c.Expression)
			validCount++
		}
	} else if inputCount > 0 {
		for _, c := range config.Kafka.Input.Option.Columns {
			if c.Name != KeywordIgnored {
				targetColumns = append(targetColumns, c.Name)
				extColumns = append(extColumns, c.Name)
				validCount++
			}
		}
	}
	targetStr := "(" + strings.Join(targetColumns[:validCount], ", ") + ")"
	extStr := strings.Join(extColumns[:validCount], ", ")

	gplog.Debug("target column %s, ext column %s", targetStr, extStr)
	return targetStr, extStr
}

func (job *Job) prepareExternalTable(config *kafkaconfig.Config) string {
	extTableDesc := extractExtTableDesc(config, job.GpfdistAddress, job.GpkafkaPrefix, job.Format, job.randomExtTable)
	return exttable.CreateExtTable(extTableDesc, job.DBConn, job.noReuse)
}

func extractExtTableDesc(config *kafkaconfig.Config, gpfdistAddress string, prefix string, dataFormat format.Format, randomExtTable bool) *exttable.GpfdistExtTableDesc {
	var errCount int64
	var errPercent int
	var err error
	if strings.HasSuffix(config.Kafka.Input.ErrorLimit, "%") {
		errCount = 0
		errPercent, err = strconv.Atoi(strings.TrimSuffix(config.Kafka.Input.ErrorLimit, "%"))
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	} else {
		errPercent = 0
		errCount, err = strconv.ParseInt(config.Kafka.Input.ErrorLimit, 10, 64)
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	}

	tableElementList := getTableElementList(config)
	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         config.Kafka.Output.Schema,
		SourceTable:          config.Kafka.Output.Table,
		DestSchema:           config.Kafka.Metadata.Schema,
		DestTable:            "",
		TableElementList:     tableElementList,
		Encrypted:            false,
		Option:               format.GetFormatOption(dataFormat),
		Format:               dataFormat.GetFormat(),
		Address:              gpfdistAddress,
		AppPrefix:            prefix,
		ErrorLimitCount:      errCount,
		ErrorLimitPercentage: int32(errPercent),
		RandomExtTable:       randomExtTable,
	}

	extTableDesc.DecideDestSchemaAndTable(config.Kafka.Metadata.Schema)
	return extTableDesc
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

func (job *Job) checkTargetTable() {
	sql := fmt.Sprintf("EXPLAIN INSERT INTO %s %s SELECT %s FROM %s %s", job.TargetTable, job.TargetColumnList, job.ExtColumnList, job.ExternalTable, job.filterSQL())
	gplog.Info("Check insert SQL: %s", sql)
	_, err := job.DBConn.Exec(sql)
	gplog.FatalOnError(err, "Check insert into target table clause failed!")
}

func (job *Job) StartBatch() {
	options := &BatchOptions{
		targetTable:      job.TargetTable,
		externalTable:    job.ExternalTable,
		targetColumnList: job.TargetColumnList,
		extColumnList:    job.ExtColumnList,
		dbconn:           job.DBConn,
		filter:           job.filterSQL(),
	}
	job.CurrentBatch = NewBatch(options)
	job.Flow.Open()
	job.Reader.SetBeginningOffset()
	job.CurrentBatch.Start()
}

func (job *Job) WaitBatch() (int64, error) {
	err := <-job.CurrentBatch.errorChan
	return job.CurrentBatch.rowsInserted, err
}

func GetDBTime(dbconn db.GPDBConnection) string {
	var now string
	err := dbconn.Get(&now, "SELECT now()::text")
	gplog.FatalOnError(err, "Failed to get db time")
	return now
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
	job.CurrentBatch.Commit()
	rejected := job.GetRejected(job.CurrentBatch.startTime, job.CurrentBatch.endTime)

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
		if job.randomExtTable {
			exttable.DropExternalTable(job.ExternalTable, job.DBConn)
		}

		//close db connection
		if job.DBConn != nil {
			job.DBConn.Close()
		}
		//wait kafka reader to stop
		<-job.Reader.DoneChan
		jobStopCallback.Stop(job)
	}()

	startTime := GetDBTime(job.DBConn)
	rowsInserted := int64(0)
	batchNum := uint64(0)
	batchTask := NewBatchTask(job.Config, batchNum, job.DBConn)
	for {
		inserted := job.doJobBatch(batchNum)
		rowCnt, elapsed := job.Flow.GetRowAndElapse()
		gplog.Debug("Batch flow read %d rows in %d ms", rowCnt, elapsed)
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
	endTime := GetDBTime(job.DBConn)
	rowsRejected := job.GetRejected(startTime, endTime)
	gplog.Info("Job finished:%s\n", job.ID)
	job.setStatus(JobStopped, "")
	job.RecordBatchProgress(nil, rowsInserted, rowsRejected)

	offsets := make(map[int32]int64)
	for _, worker := range job.Reader.Workers {
		offsets[worker.partitionID] = int64(worker.nextInsertOffset) - 1
	}
	Report(job.TargetTable, rowsInserted, rowsRejected, job.Reader.Broker, job.Reader.Topic, offsets)
}

func (job *Job) doJobBatch(batchNum uint64) int64 {
	panicked := true
	gplog.Debug("Start batch %d", batchNum)
	defer func() {
		if panicked {
			job.CurrentBatch.Rollback()
		}
	}()
	job.StartBatch()
	inserted, err := job.WaitBatch()
	if err != nil {
		gplog.FatalOnError(err, fmt.Sprintf("Failed to load batch %d", batchNum))
	}
	job.RecordBatch()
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
	job.GpkafkaPrefix = gpkafkaPrefix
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
	job.TargetColumnList, job.ExtColumnList = getColumnList(config)
	job.randomExtTable = randomExtTable
	job.ExternalTable = job.prepareExternalTable(config)
	job.TargetTable = db.GetQuotedSchemaTable(config.Kafka.Output.Schema, config.Kafka.Output.Table)
	htp := kafkaconfig.NewDefaultHistoryTableProvider()
	job.HistoryTable = createHistoryTable(config, job.DBConn, htp)
	job.checkTargetTable()
	job.Flow = flow.NewThrottle(job.BatchSize, time.Duration(job.Interval)*time.Millisecond)
	job.gpfdistServer.AddFlow(gpkafkaPrefix, job.ExternalTable, job.Flow)

	gplog.Info("Start job %s: input<broker:%s topic:%s>, output<host:%s db:%s table:%s>", job.ID, job.Reader.Broker, job.Reader.Topic,
		config.Host, config.Database, job.TargetTable)
	job.Reader.Init(quitAtEOF)
	job.initKafkaReaderOffsets()
	job.Reader.InitWorkers()
	job.Reader.SetFlow(job.Flow)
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

func (job *Job) GetRejected(startTime string, endTime string) int64 {
	sql := fmt.Sprintf(`SELECT count(*) from gp_read_error_log('%s')
	WHERE cmdtime >= '%v'
	AND cmdtime <= '%v'`, job.ExternalTable, startTime, endTime)
	gplog.Info(sql)

	var rowsRejected int64
	err := job.DBConn.Get(&rowsRejected, sql)
	gplog.FatalOnError(err, "Fail to get rejected count")
	return rowsRejected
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

// filterSql transfer filter description to sql which with 'where' keyword ahead
func (job *Job) filterSQL() string {
	filter := job.Config.Kafka.Output.Filter
	if "" == filter {
		return ""
	}
	return " where " + filter
}
