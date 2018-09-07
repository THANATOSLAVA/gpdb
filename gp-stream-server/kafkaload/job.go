package kafkaload

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/kafkaload/common"
	"github.com/greenplum-db/gpss/kafkaload/format"
	"github.com/greenplum-db/gpss/utils/db"
	"github.com/greenplum-db/gpss/utils/exttable"
	"github.com/greenplum-db/gpss/utils/flow"
	"github.com/greenplum-db/gpss/utils/gpfdist"
	"github.com/pkg/errors"
)

type Job struct {
	TargetTable      string
	ExternalTable    string
	ExtColumnList    string
	TargetColumnList string
	HistoryTable     string
	GpfdistAddress   string
	BatchSize        int64
	Interval         int64

	DBConn        db.GPDBConnection
	Flow          flow.ThrottleFlow
	GpfdistServer gpfdist.GpfdistServer
	CurrentBatch  *Batch
	Reader        KafkaReader
	Format        format.Format
}

func setupDBConn(config *common.Config) db.GPDBConnection {
	conn, err := db.OpenDBConn(config.Database, config.User, config.Host, config.Port)
	gplog.FatalOnError(err, "Failed to connect database")
	return conn
}

func getTableElementList(config *common.Config) string {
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

func getColumnList(config *common.Config) (target string, ext string) {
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

	gplog.Info("target column %s, ext column %s", targetStr, extStr)
	return targetStr, extStr
}

func prepareExternalTable(config *common.Config, gpfdistAddress string, DBConn db.GPDBConnection, format format.Format) string {
	extTableDesc := extractExtTableDesc(config, gpfdistAddress, format)
	return exttable.CreateExtTable(extTableDesc, DBConn)
}

func extractExtTableDesc(config *common.Config, gpfdistAddress string, dataFormat format.Format) *exttable.GpfdistExtTableDesc {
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
		AppPrefix:            GPKafkaloadPrefix,
		ErrorLimitCount:      errCount,
		ErrorLimitPercentage: int32(errPercent),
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

func checkTargetTable(config *common.Config, DBConn db.GPDBConnection) {
	exist, err := DBConn.CheckTableExist(config.Kafka.Output.Schema, config.Kafka.Output.Table)
	gplog.FatalOnError(err, "Connect to gpdb failed")
	if !exist {
		gplog.Fatal(nil, "Relation \"%s.%s\" does not exist", config.Kafka.Output.Schema, config.Kafka.Output.Table)
	}

	columns, err := DBConn.DescribeTable(config.Kafka.Output.Schema, config.Kafka.Output.Table)
	gplog.FatalOnError(err, "Failed to describe table")

	if len(config.Kafka.Output.Mapping) > 0 {
		for _, c := range config.Kafka.Output.Mapping {
			if !isTargetColumn(c.Name, columns) {
				gplog.Fatal(errors.Errorf("Column %s doesn't exist in \"%s.%s\"",
					c.Name, config.Kafka.Output.Schema, config.Kafka.Output.Table), "")
			}
		}
	} else {
		for _, c := range config.Kafka.Input.Option.Columns {
			if !isTargetColumn(c.Name, columns) {
				gplog.Fatal(errors.Errorf("Column %s doesn't exist in \"%s.%s\"",
					c.Name, config.Kafka.Output.Schema, config.Kafka.Output.Table), "")
			}
		}
	}
}

func (job *Job) GetFlow(key string) flow.Flow {
	return job.Flow
}

// RegisterFlow implements the FlowManager interface, never used
// in kafkaload as we only have one flow.
func (job *Job) RegisterFlow(flow flow.Flow, key string) error {
	return nil
}

func (job *Job) StartBatch() {
	job.CurrentBatch = NewBatch(job.TargetTable, job.ExternalTable, job.TargetColumnList, job.ExtColumnList, job.DBConn)
	job.Flow.Open()
	job.Reader.SetBeginningOffset()
	job.CurrentBatch.Start()
}

func (job *Job) WaitBatch() (int64, error) {
	err := <-job.CurrentBatch.errorChan
	return job.CurrentBatch.rowsInserted, err
}

func (job *Job) GetDBTime() string {
	var now string
	err := job.DBConn.Connection().Get(&now, "SELECT now()::text")
	gplog.FatalOnError(err, "Failed to get db time")
	return now
}

func (job *Job) RecordBatch() {
	//record beginning and ending offset
	var offset BatchOffset
	for _, worker := range job.Reader.Workers {
		offset.beginning = int64(worker.firstInsertOffset)
		offset.ending = int64(worker.nextInsertOffset)
		if offset.beginning <= offset.ending {
			job.CurrentBatch.RecordHistory(job.HistoryTable, historyTableVersion, job.Reader.Topic, offset, worker.partitionID)
		} else {
			gplog.Info("Empty record for worker %d, offset[%d, %d]", worker.id, offset.beginning, offset.ending)
		}
	}
	job.CurrentBatch.Commit()
}

func (job *Job) Start() {
	job.GpfdistServer.Start()
	defer job.GpfdistServer.Stop()

	job.initKafkaReaderOffsets()
	job.Reader.Connect()
	job.Reader.SetFlow(job.Flow)
	job.Reader.Start()
	defer func() {
		<-job.Reader.DoneChan
	}()
	defer job.Reader.Close()

	startTime := job.GetDBTime()
	batchNum := 0
	rowsInserted := int64(0)
	for {
		gplog.Info("Start batch %d", batchNum)
		job.StartBatch()
		inserted, err := job.WaitBatch()
		if err != nil {
			gplog.Fatal(nil, "Failed to load batch %d: %v", batchNum, err)
		}
		job.RecordBatch()

		rowCnt, elapsed := job.Flow.GetRowAndElapse()
		gplog.Info("Batch flow read %d rows in %d ms", rowCnt, elapsed)
		gplog.Info("End batch %d: load %d rows", batchNum, inserted)
		rowsInserted += inserted
		batchNum++

		if job.Reader.IsDone() {
			gplog.Debug("Job finish as kafka read worker finished\n")
			break
		}
	}

	endTime := job.GetDBTime()
	sql := fmt.Sprintf(`SELECT count(*) from gp_read_error_log('%s')
	WHERE cmdtime >= '%v'
	AND cmdtime <= '%v'`, job.ExternalTable, startTime, endTime)
	gplog.Info(sql)

	var rowsRejected int64
	err := job.DBConn.Connection().Get(&rowsRejected, sql)
	gplog.FatalOnError(err, "Fail to get rejected count")
	gplog.Info("Job finished\n")

	offsets := make(map[int32]int64)
	for _, worker := range job.Reader.Workers {
		offsets[worker.partitionID] = int64(worker.nextInsertOffset) - 1
	}
	Report(job.TargetTable, rowsInserted, rowsRejected, job.Reader.Broker, job.Reader.Topic, offsets)
}

func NewJob(config *common.Config, quitAtEOF bool) *Job {
	var job Job
	defer func() {
		if err := recover(); err != nil {
			if job.DBConn != nil {
				job.DBConn.Close()
			}
			panic(err)
		}
	}()

	granularity, _ := strconv.Atoi(config.Debug.Granularity)

	job.BatchSize, _ = strconv.ParseInt(config.Kafka.Commit.MaxRow, 10, 64)
	job.Interval, _ = strconv.ParseInt(config.Kafka.Commit.Interval, 10, 64)

	job.Format = format.NewFormat(&config.Kafka.Input.Option)
	job.DBConn = setupDBConn(config)
	checkTargetTable(config, job.DBConn)
	job.TargetColumnList, job.ExtColumnList = getColumnList(config)
	job.GpfdistAddress = fmt.Sprintf("%s:%v", config.Kafka.Input.LocalHostname, config.Kafka.Input.LocalPort)
	job.ExternalTable = prepareExternalTable(config, job.GpfdistAddress, job.DBConn, job.Format)
	job.TargetTable = db.GetQuotedSchemaTable(config.Kafka.Output.Schema, config.Kafka.Output.Table)
	job.HistoryTable = createHistoryTable(config, job.DBConn)

	job.Flow = flow.NewThrottle(job.BatchSize, time.Duration(job.Interval)*time.Millisecond, granularity)
	job.GpfdistServer = gpfdist.GpfdistServer{
		Prefix:        GPKafkaloadPrefix,
		ListenAddress: job.GpfdistAddress,
		Flows:         &job,
	}
	job.Reader = NewKafkaReader(config, quitAtEOF, job.Format, granularity)
	return &job
}

func (job *Job) initKafkaReaderOffsets() {
	//fetch offsets from db
	fetchPartition(&job.Reader.Offsets, job.Reader.Topic, job.HistoryTable, job.DBConn)
	// offsets is empty,fetch earliest offsets from kafka
	if len(job.Reader.Offsets) == 0 {
		gplog.Debug("Partition offset is earliest ")
		job.Reader.Offsets = job.Reader.GetEarliestOffsets()
	} else {
		gplog.Debug("Got offsets from db")
	}
	if job.Reader.Offsets == nil || len(job.Reader.Offsets) == 0 {
		gplog.Fatal(errors.Errorf("Failed to get offset data for topic:%s", job.Reader.Topic), "")
	}
}

func (job *Job) handleSignal() {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGINT)
	go func() {
		sig := <-sigChannel
		switch sig {
		case syscall.SIGINT:
			gplog.Info("receive sig %v", sig)
			ReceiveSigInt = true
			//Reader.Close() will be called in job.Start() defer. Make sure it's safe to call twince
			job.Reader.Close()
		default:
			gplog.Info("ingore sig %v", sig)
		}
	}()
}
