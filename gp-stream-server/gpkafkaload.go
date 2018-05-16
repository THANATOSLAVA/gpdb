// +build gpkafkaload

package main

import (
	"fmt"
	"os"
	"runtime"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	. "github.com/greenplum-db/gpss/kafkaload"
	"github.com/greenplum-db/gpss/utils/db"
	"github.com/pkg/errors"
)

func gpkafkaLogPrefix(level string) string {
	logTimestamp := operating.System.Now().Format("20060102:15:04:05")
	frameCount := 3
	_, file, line, ok := runtime.Caller(frameCount)

	if ok {
		for file[len(file)-8:] == "gplog.go" {
			// Skip this frame if it's still in gplog library.
			// We want the first frame that calls gplog functions.
			frameCount++
			_, file, line, ok = runtime.Caller(frameCount)
		}
		return fmt.Sprintf("%s %s %s:%v: ", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpkafkaload"), level), file, line)
	} else {
		return fmt.Sprintf("%s %s", logTimestamp, fmt.Sprintf(gplog.GetHeader("gpkafkaload"), level))
	}
}

func initializeLogger() {
	gplog.InitializeLogging("gpkafkaload", "")
	gplog.SetLogPrefixFunc(gpkafkaLogPrefix)
}

func setup() {
	initializeLogger()
}

func readFromKafka(config *Config) string {
	kafkaR := KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          10003,
		SessionTimeOut: 2000,
	}

	defer kafkaR.Close()
	kafkaR.Connect()
	kafkaR.SetPartition(0)
	return kafkaR.ReadOnce(2000)
}

func ingestDatabase(config *Config, content string) int64 {
	dbconn, err := db.OpenDBConn(config.Database, config.User, config.Host, config.Port)
	gplog.FatalOnError(err, fmt.Sprintf("Failed to connect to DB %s", config.Database))

	defer dbconn.Close()

	schema := "public"
	if config.Kafka.Output.Schema != "" {
		schema = config.Kafka.Output.Schema
	}
	schemaTable := db.GetQuotedSchemaTable(schema, config.Kafka.Output.Table)
	sql := fmt.Sprintf("INSERT INTO %s VALUES('%s')", schemaTable, content)
	result, err := dbconn.ExecuteSQL(sql)
	gplog.FatalOnError(err, fmt.Sprintf("Failed to insert into table %s", config.Kafka.Output.Table))

	rowsInserted, _ := result.RowsAffected()
	return rowsInserted
}

func tearDown() {
	if err := recover(); err != nil {
		fmt.Printf("%v", err)
	}
	errorCode := gplog.GetErrorCode()
	os.Exit(errorCode)
}

func main() {
	defer tearDown()
	setup()

	if len(os.Args) != 2 {
		gplog.Fatal(errors.Errorf("Usage: \"kafkaloader <config file>\""), "")
	}

	configFile := os.Args[1]
	config := ParseConfig(configFile)

	rowContent := readFromKafka(config)
	if rowContent == "" {
		gplog.Fatal(errors.Errorf("Content from kafka is empty"), "")
	}

	rowsInserted := ingestDatabase(config, rowContent)
	fmt.Printf("Inserted %d rows\n", rowsInserted)
}
