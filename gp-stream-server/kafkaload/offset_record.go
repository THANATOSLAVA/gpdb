package kafkaload

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"time"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pivotal/gp-stream-server/utils/db"
)

type HistoryRecordV1 struct {
	StartTime   time.Time
	EndTime     time.Time
	BeginOffset int64
	EndOffset   int64
	PartitionID int
}

func (record *HistoryRecordV1) Format() string {
	return fmt.Sprintf("%v\t%v\t%v\t%v\t%v", record.PartitionID,
		record.StartTime.Format(time.RFC3339), record.EndTime.Format(time.RFC3339),
		record.BeginOffset, record.EndOffset)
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

func getHistoryTable(config *Config) string {
	// Generate history table name
	hasher := md5.New()
	hasher.Write([]byte(config.Kafka.Metadata.Schema))
	hasher.Write([]byte(config.Kafka.Output.Table))
	hasher.Write([]byte(config.Kafka.Input.Source.Topic))
	result := hasher.Sum(nil)

	historyTable := "gpkafka_" + config.Kafka.Output.Table + "_" + hex.EncodeToString(result)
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
