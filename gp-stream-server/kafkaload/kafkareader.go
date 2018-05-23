package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/confluentinc/confluent-kafka-go/kafka"
)

type KafkaReader struct {
	Broker         string
	Topic          string
	Group          int
	SessionTimeOut int
	consumer       *kafka.Consumer
}

func (reader *KafkaReader) Connect() {
	consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":    reader.Broker,
		"group.id":             reader.Group,
		"session.timeout.ms":   reader.SessionTimeOut,
		"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest", "enable.auto.commit": "false"}})
	gplog.FatalOnError(err, "Failed to create consumer")

	reader.consumer = consumer
	gplog.Debug("Created Consumer %v\n", consumer)
}

func (reader *KafkaReader) Close() {
	reader.consumer.Close()
}

func (reader *KafkaReader) getPartitionIDs() []int32 {
	return []int32{1}
}

func (reader *KafkaReader) SetPartition(partitionNum int32) {
	partition := kafka.TopicPartition{
		Topic:     &reader.Topic,
		Partition: partitionNum,
		Offset:    0,
	}

	err := reader.consumer.Unassign()
	gplog.FatalOnError(err, "Failed to unassign consumer")

	err = reader.consumer.Assign([]kafka.TopicPartition{partition})
	gplog.FatalOnError(err, "Failed to assign consumer")

	gplog.Info("Kafka set partition %d\n", partitionNum)
}

func (reader *KafkaReader) ReadBatch(msgCount int, timeout int) ([][]byte, bool) {
	i := 0
	messages := make([][]byte, 0)
	for i < msgCount {
		events := reader.consumer.Poll(timeout)
		if events == nil {
			gplog.Error("Kafka poll timeout after %d ms\n", timeout)
			return messages, false
		}

		switch event := events.(type) {
		case *kafka.Message:
			gplog.Info("Kafka read message on %s:\n%s\n",
				event.TopicPartition, string(event.Value))
			messages = append(messages, event.Value)
			i++
		case kafka.PartitionEOF:
			gplog.Info("Kafka EOF reached %v\n", event)
			return messages, false
		case kafka.Error:
			gplog.Error("Kafka read error: %v\n", event)
			return messages, false
		case kafka.OffsetsCommitted:
			gplog.Info("Kafka offset committed: %v, continue.\n", event)
			continue
		default:
			gplog.Info("Kafka read got event %v. Ignored.\n", event)
			return messages, false
		}
	}

	return messages, true
}
