package kafkaload

import (
	"fmt"
	"github.com/pivotal/gp-stream-server/services"
	"os"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
)

type highLevelConsumer struct {
	services.JobLogger

	consumer   *kafka.Consumer
	topic      string
	partitions kafka.TopicPartitions
	offs       []int64
}

func newHighLevelConsumer(topic string, builder *KafkaConsumerBuilder) (*highLevelConsumer, error) {
	consumer, err := builder.NewHighLevelConsumer()
	if err != nil {
		return nil, err
	}

	return &highLevelConsumer{
		consumer:   consumer,
		topic:      topic,
		partitions: make([]kafka.TopicPartition, 0),
	}, nil
}

// Close the consumer
func (hc *highLevelConsumer) Close() error {
	return hc.consumer.Close()
}

func (hc *highLevelConsumer) handleEvent(ev kafka.Event) *rdkafka.Message {
	message := &rdkafka.Message{}
	switch e := ev.(type) {
	case *kafka.Message:
		message.Topic = e.TopicPartition.Topic
		message.Key = e.Key
		message.Value = e.Value
		message.Partition = e.TopicPartition.Partition
		message.Offset = int64(e.TopicPartition.Offset)
		message.Ts = e.Timestamp.UnixMilli()
		if e.TopicPartition.Error != nil {
			message.Err = rdkafka.ErrControlMessage
		} else {
			message.Err = rdkafka.NoError
		}
	case kafka.PartitionEOF:
		message.Topic = e.Topic
		message.Partition = e.Partition
		message.Offset = int64(e.Offset)
		message.Err = rdkafka.ErrPartitionEOF
	case kafka.Error:
		fmt.Fprintf(os.Stderr, "Error: %v\n", e)
		hc.Debugf("error message: %v", e)
		return nil
	default:
		hc.Debugf("Ignored message: %v", e)
		return nil
	}
	return message
}

func (hc *highLevelConsumer) pollEvents(timeout int, batchsize int) []rdkafka.Message {
	messages := []rdkafka.Message{}
	msgCount := 0
	timer := time.NewTimer(time.Millisecond * time.Duration(timeout))
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			return messages

		case ev := <-hc.consumer.Events():
			message := hc.handleEvent(ev)
			if message != nil {
				messages = append(messages, *message)
				msgCount++
				l := len(hc.offs)
				// return messages if the offset is one of partition offsets to check alignment
				if l > 1 && message.Offset < hc.offs[l-1] {
					for _, off := range hc.offs {
						// offset hits one of the recorded offsets, should return immediately
						if message.Offset+1 == off {
							return messages
						}
					}
				}
				if msgCount >= batchsize {
					return messages
				}
			}
		}
	}
}

func (hc *highLevelConsumer) PollBatch(partition int32, timeout int, batchsize int) []rdkafka.Message {
	return hc.pollEvents(timeout, batchsize)
}

func (hc *highLevelConsumer) StartConsume(partition int32, offsets []int64, batchsize int) error {
	hc.offs = offsets
	topicPartition := kafka.TopicPartition{
		Topic:     &hc.topic,
		Partition: partition,
		Offset:    (kafka.Offset)(offsets[0]), // offsets[0] is the earliest offset to be loaded
	}

	// assign will replace the current assignment, so append new topicPartition firstly
	hc.partitions = append(hc.partitions, topicPartition)
	err := hc.consumer.Assign(hc.partitions)

	return err
}

func (hc *highLevelConsumer) StopConsume(partition int32) {
	err := hc.consumer.Unassign()
	if err != nil {
		hc.Errorln("fail to stop consume")
	}
}

// OffsetCommit sync commits partition offset
func (hc *highLevelConsumer) OffsetCommit(offsets []kafka.TopicPartition) error {
	_, err := hc.consumer.CommitOffsets(offsets)
	return err
}

// GetCommittedOffsets gets committed offsets by topic and partitions
func (hc *highLevelConsumer) GetCommittedOffsets(partitions []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error) {
	return hc.consumer.Committed(partitions, timeoutMs)
}
