package kafkaload

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/utils/db"
	"github.com/greenplum-db/gpss/utils/exttable"
	"github.com/greenplum-db/gpss/utils/gpfdist"
)

type Job struct {
	TargetTable    string
	ExternalTable  string
	GpfdistAddress string
	DBConn         db.GPDBConnection
	CurrentBatch   *Batch
}

func (job *Job) GetChannel(key string) (<-chan [][]byte, bool) {
	if job.CurrentBatch == nil {
		return nil, false
	}
	return job.CurrentBatch.GetChannel(), true
}

func setupDBConn(config *Config) db.GPDBConnection {
	conn, err := db.OpenDBConn(config.Database, config.User, config.Host, config.Port)
	gplog.FatalOnError(err, "Failed to connect database")
	return conn
}

func prepareExternalTable(config *Config, gpfdistAddress string, DBConn db.GPDBConnection) string {
	var errCount int64
	var errPercent int
	var err error
	if strings.HasSuffix(config.Kafka.Input.ErrorLimit, "%") {
		errCount = 0
		errPercent, err = strconv.Atoi(strings.TrimSuffix(config.Kafka.Input.ErrorLimit, "%"))
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	} else {
		errPercent = 0
		errCount, err = strconv.ParseInt(config.Kafka.Input.ErrorLimit, 0, 0)
		gplog.FatalOnError(err, "ERROR_LIMIT is invalid")
	}

	// Create external table
	extTableDesc := &exttable.GpfdistExtTableDesc{
		SourceSchema:         config.Kafka.Output.Schema,
		SourceTable:          config.Kafka.Output.Table,
		DestSchema:           "",
		DestTable:            "",
		Encrypted:            false,
		Option:               "",
		Format:               "csv",
		Address:              gpfdistAddress,
		AppPrefix:            GPKafkaloadPrefix,
		ErrorLimitCount:      errCount,
		ErrorLimitPercentage: int32(errPercent),
	}
	//TODO: staging schema?
	extTableDesc.DecideDestSchemaAndTable("")

	return exttable.CreateExtTable(extTableDesc, DBConn)
}

func (job *Job) startGpfdist() {
	gpfdistServer := gpfdist.GpfdistServer{
		Prefix:        GPKafkaloadPrefix,
		ListenAddress: job.GpfdistAddress,
		ChannelMap:    job,
	}
	gpfdistServer.Start()

	//TODO:
	time.Sleep(time.Second * 3)
}

func (job *Job) WriteBatchData(message string) {
		job.CurrentBatch.Write([][]byte{
			[]byte(message),
		})
}

func (job *Job) StartBatch() {
	job.CurrentBatch = NewBatch(job.TargetTable, job.ExternalTable, job.DBConn)
	job.CurrentBatch.Start()
}

func (job *Job) WaitBatch() int64 {
	return job.CurrentBatch.Commit()
}

func NewJob(config *Config) *Job {
	var job Job
	defer func() {
		if err := recover(); err != nil {
			if job.DBConn != nil {
				job.DBConn.Close()
			}
			panic(err)
		}
	}()

	job.GpfdistAddress = fmt.Sprintf("%s:%v", config.Kafka.Input.LocalHostname, config.Kafka.Input.LocalPort)
	job.DBConn = setupDBConn(config)
	job.ExternalTable = prepareExternalTable(config, job.GpfdistAddress, job.DBConn)
	job.TargetTable = db.GetQuotedSchemaTable(config.Kafka.Output.Schema, config.Kafka.Output.Table)
	job.startGpfdist()
	return &job
}
