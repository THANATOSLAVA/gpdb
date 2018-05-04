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

func (reader *KafkaReader) Connect() error {
	consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":    reader.Broker,
		"group.id":             reader.Group,
		"session.timeout.ms":   reader.SessionTimeOut,
		"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest", "enable.auto.commit": "false"}})

	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create consumer: %s\n", err)
		return err
	}

	fmt.Printf("Created Consumer %v\n", consumer)

	reader.consumer = consumer
	return nil
}

func (reader *KafkaReader) getPartitionIDs() []int32 {
	return []int32{1}
}

func (reader *KafkaReader) SetPartition(partitionNum int32) error {
	partition := kafka.TopicPartition{
		Topic:     &reader.Topic,
		Partition: partitionNum,
		Offset:    0}
	err := reader.consumer.Unassign()
	if err != nil {
		fmt.Printf("Failed to unassign consumer: %v", err)
		return err
	}
	err = reader.consumer.Assign([]kafka.TopicPartition{partition})
	if err != nil {
		fmt.Printf("Failed to assign consumer: %v", err)
		return err
	}

	return nil
}

func (reader *KafkaReader) ReadOnce(timeout int) string {
	events := reader.consumer.Poll(timeout)
	if events == nil {
		return ""
	}

	switch event := events.(type) {
	case *kafka.Message:
		fmt.Printf("%% Message on %s:\n%s\n",
			event.TopicPartition, string(event.Value))
		return string(event.Value)
	case kafka.PartitionEOF:
		fmt.Printf("%% Reached %v\n", event)
	case kafka.Error:
		fmt.Fprintf(os.Stderr, "%% Error: %v\n", event)
	default:
		fmt.Printf("Ignored %v\n", event)
	}

	return ""
}
