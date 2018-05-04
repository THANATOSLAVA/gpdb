package main

import (
	"fmt"
	"os"

	. "github.com/greenplum-db/gpss/kafka/config"
	. "github.com/greenplum-db/gpss/kafka/loader"
	"github.com/greenplum-db/gpss/utils/db"
)

func main() {
	configFile := os.Args[1]
	config, err := ParseConfig(configFile)
	if err != nil {
		fmt.Printf("Invalid config file: %s", configFile)
		return
	}
	var rowContent string
	kafkaR := KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          10003,
		SessionTimeOut: 6000,
	}
	err = kafkaR.Connect()
	if err != nil {
		fmt.Println("Failed to connect to kafka broker")
		return
	}

	err = kafkaR.SetPartition(0)
	if err != nil {
		fmt.Println("Failed to set partition")
		return
	}

	rowContent = kafkaR.ReadOnce(100)
	if rowContent == "" {
		fmt.Println("Content from kafka is empty")
		return
	}

	dbconn, err := db.OpenDBConn(config.Database, config.User, config.Host, config.Port)
	if err != nil {
		fmt.Printf("Failed to connect to DB %s. error:%v \n", config.Database, err)
		return
	}

	defer dbconn.Close()
	result, err := dbconn.InsertOneRowIntoTable("public", config.Kafka.Output.Table, rowContent)
	if err != nil {
		fmt.Printf("Failed to insert into table %s. error:%v \n", config.Kafka.Output.Table, err)
		return
	}

	rowsInserted, _ := result.RowsAffected()
	fmt.Printf("Inserted %d rows\n", rowsInserted)
}
