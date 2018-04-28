package main

import (
	"fmt"
	. "github.com/greenplum-db/gpss/kafka/config"
	. "github.com/greenplum-db/gpss/kafka/loader"
	"os"
)

func main() {
	configFile := os.Args[1]
	config, err := ParseConfig(configFile)
	if err != nil {
		panic(err)
	}
	var rowContent string
	kafkaR := KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          10003,
		SessionTimeOut: 6000,
	}
	kafkaR.Connect()
	kafkaR.SetPartition(0)
	rowContent = kafkaR.ReadOnce(100)
	if rowContent == "" {
		fmt.Println("Content from kafka is empty")
	}
	InsertOneRowIntoTable(rowContent, config)

}
