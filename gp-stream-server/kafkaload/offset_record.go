package kafkaload

import (
	"crypto/md5"
	"encoding/hex"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/utils/db"
)

var historyTableV1 = [...]db.ColumnDesc{
	{"startTime", "timestamp", false},
	{"endTime", "timestamp", false},
	{"beginOffset", "bigint", false},
	{"endOffset", "bigint", false}, //it records the next insert's beginning offset
	{"partitionID", "int", true},
	{"topic", "text", false},
	{"targetTable", "text", false},
	{"version", "text", false},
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
		sql := db.GenerateCreateTableSQL(historyQuotedTable, historyTableV1[0:])
		_, err := DBConn.ExecuteSQL(sql)
		gplog.FatalOnError(err, "Failed to create history table")
	}

	return historyQuotedTable
}
