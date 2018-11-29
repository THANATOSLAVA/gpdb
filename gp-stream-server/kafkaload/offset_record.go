package kafkaload

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

type HistoryRecordV1 struct {
	StartTime   time.Time
	EndTime     time.Time
	BeginOffset int64
	EndOffset   int64
	PartitionID int32
}

func (record *HistoryRecordV1) Format() string {
	return fmt.Sprintf("%v\t%v\t%v\t%v\t%v", record.PartitionID,
		record.StartTime.Format(time.RFC3339), record.EndTime.Format(time.RFC3339),
		record.BeginOffset, record.EndOffset)
}

func NewHistoryRecordV1(record string) *HistoryRecordV1 {
	parts := strings.Split(record, "\t")
	if len(parts) != 5 {
		return nil
	}
	var r HistoryRecordV1

	p, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil
	}
	r.PartitionID = int32(p)

	r.StartTime, err = time.Parse(time.RFC3339, parts[1])
	if err != nil {
		return nil
	}

	r.EndTime, err = time.Parse(time.RFC3339, parts[2])
	if err != nil {
		return nil
	}

	r.BeginOffset, err = strconv.ParseInt(parts[3], 0, 64)
	if err != nil {
		return nil
	}

	r.EndOffset, err = strconv.ParseInt(parts[4], 0, 64)
	if err != nil {
		return nil
	}

	return &r
}

var historyTableV1 = [...]db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamptz", Distributed: false},
	{ColName: "endTime", ColType: "timestamptz", Distributed: false},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	{ColName: "partitionID", ColType: "int", Distributed: true},
	{ColName: "topic", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

const historyTableVersion = "V1.0"

//If need to add db ip and port to hash value
func getHistoryTable(config *Config) string {
	historyTable := "gpkafka_" + config.Kafka.Output.Table + "_" + GetConfigKey(config)
	return historyTable
}

//Return history table name with schema
func createHistoryTable(config *Config, DBConn db.GPDBConnection) string {
	historySchema := config.Kafka.Metadata.Schema
	historyTable := getHistoryTable(config)
	historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)
	isExist, err := DBConn.CheckTableExist(historySchema, historyTable)
	gplog.FatalOnError(err, "Failed to check table exist")

	if !isExist {
		//create table
		_, err := DBConn.CreateTable(historyQuotedTable, historyTableV1[0:])
		gplog.FatalOnError(err, "Failed to create history table")
	}

	return historyQuotedTable
}

func fetchPartition(topic string, table string, DBConn db.GPDBConnection) []kafka.TopicPartition {
	offsets := []kafka.TopicPartition{}
	sql := fmt.Sprintf(`SELECT partitionId as Partition, MAX(endOffset) as Offset
	FROM %s
	GROUP BY (partitionId)
	ORDER BY (partitionId)
	`, table)
	gplog.Debug("select record history from table %s", table)
	err := DBConn.Select(&offsets, sql)
	gplog.FatalOnError(err, "Select from gpdb error")
	for i := 0; i < len(offsets); i++ {
		offsets[i].Topic = &topic
	}
	return offsets
}
