// +build gpkafkaload

package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/greenplum-db/gpss/kafkaload"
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

func initializeGlobal() {
	kafkaload.GPKafkaloadPrefix = "gpkafkaload"
}

func setup() {
	initializeLogger()
	initializeGlobal()
}

func connectKafka(config *kafkaload.Config) kafkaload.KafkaReader {
	kafkaR := kafkaload.KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          10003,
		SessionTimeOut: 2000,
	}

	kafkaR.Connect()
	return kafkaR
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
		gplog.Fatal(errors.Errorf("Usage: \"kafkaloader <config file>\"\n"), "")
	}

	configFile := os.Args[1]
	config := kafkaload.ParseConfig(configFile)
	rowsInserted := int64(0)

	job := kafkaload.NewJob(config)
	kafkaReader := connectKafka(config)
	kafkaReader.Start(2000)
	defer kafkaReader.Close()

	batchSize := 1000
	timeOut := 2000
	batchNum := 0
	for {
		messages := kafkaReader.ReadBatch(batchSize, time.Duration(timeOut)*time.Millisecond)
		if len(messages) == 0 {
			gplog.Info("Read empty content from kafka")
			break
		}

		for i, msg := range messages {
			gplog.Debug("Read %d messages from kafka: %v", i, string(msg))
		}

		job.StartBatch()
		job.WriteBatchData(messages)

		inserted := job.WaitBatch()
		gplog.Info("Inserted batch %d: batch size: %d", batchNum, inserted)

		batchNum++
		rowsInserted += inserted
	}

	fmt.Printf("Inserted %d rows\n", rowsInserted)
}
