package loader

import (
	"fmt"
	"os"

	"github.com/confluentinc/confluent-kafka-go/kafka"
)

type KafkaReader struct {
	Broker         string
	Topic          string
	Group          int
	SessionTimeOut int
	consumer       *kafka.Consumer
}

func (reader *KafkaReader) Connect() bool {
	c, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":    reader.Broker,
		"group.id":             reader.Group,
		"session.timeout.ms":   reader.SessionTimeOut,
		"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest", "enable.auto.commit": "false"}})

	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create consumer: %s\n", err)
		os.Exit(1)
	}

	fmt.Printf("Created Consumer %v\n", c)

	reader.consumer = c
	return true
}

func (reader *KafkaReader) getPartitionIDs() []int32 {
	return []int32{1}
}

func (reader *KafkaReader) SetPartition(partitionNum int32) bool {
	partition := kafka.TopicPartition{
		Topic:     &reader.Topic,
		Partition: partitionNum,
		Offset:    0}
	reader.consumer.Unassign()
	reader.consumer.Assign([]kafka.TopicPartition{partition})
	return true
}

func (reader *KafkaReader) ReadOnce(timeout int) string {
	ev := reader.consumer.Poll(timeout)
	if ev == nil {
		return ""
	}

	switch e := ev.(type) {
	case *kafka.Message:
		fmt.Printf("%% Message on %s:\n%s\n",
			e.TopicPartition, string(e.Value))
		return string(e.Value)
	case kafka.PartitionEOF:
		fmt.Printf("%% Reached %v\n", e)
	case kafka.Error:
		fmt.Fprintf(os.Stderr, "%% Error: %v\n", e)
	default:
		fmt.Printf("Ignored %v\n", e)
	}

	return ""
}
