package kafkaload

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/utils/db"
)

var historyTableV1 = [...]db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamp", Distributed: false},
	{ColName: "endTime", ColType: "timestamp", Distributed: false},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	{ColName: "partitionID", ColType: "int", Distributed: true},
	{ColName: "topic", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

const historyTableVersion = "V1.0"

//Return history table name with schema
func createHistoryTable(config *Config, DBConn db.GPDBConnection) string {
	// Generate history table name
	hasher := md5.New()
	hasher.Write([]byte(config.Kafka.Output.Schema))
	hasher.Write([]byte(config.Kafka.Output.Table))
	hasher.Write([]byte(config.Kafka.Input.Source.Topic))
	result := hasher.Sum(nil)

	historySchema := config.Kafka.Output.Schema
	historyTable := "gpkafka_" + config.Kafka.Output.Table + "_" + hex.EncodeToString(result)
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

func fetchPartition(offsets *[]kafka.TopicPartition, topic string, table string, DBConn db.GPDBConnection) {
	sql := fmt.Sprintf(`SELECT partitionId as Partition, MAX(endOffset) as Offset
	FROM %s
	GROUP BY (partitionId)
	`, table)
	gplog.Debug("select record history from table %s", table)
	err := DBConn.Select(offsets, sql)
	gplog.FatalOnError(err, "Select from gpdb error")
	for i := 0; i < len(*offsets); i++ {
		offset := &(*offsets)[i]
		offset.Topic = &topic
	}
}
