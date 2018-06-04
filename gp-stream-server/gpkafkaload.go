// +build gpkafkaload

package main

import (
	"fmt"
	"os"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/kafkaload"
	"github.com/pkg/errors"
)

func initializeLogger() {
	gplog.InitializeLogging("gpkafkaload", "")
	gplog.SetLogPrefixFunc(kafkaload.GPKafkaLogPrefix)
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
		fmt.Printf("%v\n", err)
	}

	kafkaload.ErrCode = gplog.GetErrorCode()
}

func main() {
	entry()
	os.Exit(kafkaload.ErrCode)
}

func entry() {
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
	kafkaReader.Start()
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

		inserted, err := job.WaitBatch()

		if err != nil {
			gplog.Fatal(nil, "Failed to load batch %d: %v", batchNum, err)
		}

		gplog.Info("Inserted batch %d: batch size: %d", batchNum, inserted)

		batchNum++
		rowsInserted += inserted

		kafkaReader.Check()
	}

	fmt.Printf("Inserted %d rows\n", rowsInserted)
}
