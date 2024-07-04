package kafkaload

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/services"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
)

var _ kafkaConsumer = (*highLevelConsumer)(nil)

type highLevelConsumer struct {
	services.JobLogger

	mu         sync.Mutex
	closed     bool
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
		closed:     false,
		consumer:   consumer,
		topic:      topic,
		partitions: make([]kafka.TopicPartition, 0),
	}, nil
}

// Close the consumer
func (hc *highLevelConsumer) Close() error {
	hc.mu.Lock()
	defer hc.mu.Unlock()
	if hc.closed {
		return nil
	}
	hc.closed = true
	return hc.consumer.Close()
}

func (hc *highLevelConsumer) handleEvent(ev kafka.Event, options rdkafka.PollOptions) *rdkafka.Message {
	message := &rdkafka.Message{}
	switch e := ev.(type) {
	case *kafka.Message:
		message.Topic = e.TopicPartition.Topic
		message.Key = e.Key
		message.Value = e.Value
		if options.WithHeader {
			var (
				headers       = make(map[string]any)
				binaryHeaders = options.BinaryHeaders
			)
			for _, header := range e.Headers {
				if _, ok := headers[header.Key]; ok {
					hc.Warnf("duplicated header: %s will be ignored", header.Key)
					continue
				}
				if _, ok := binaryHeaders[header.Key]; ok {
					headers[header.Key] = header.Value
				} else {
					headers[header.Key] = string(header.Value)
				}
			}
			message.Headers = headers
		}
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

func (hc *highLevelConsumer) pollEvents(options rdkafka.PollOptions) []rdkafka.Message {
	var (
		messages []rdkafka.Message
		msgCount = 0
		timer    = time.NewTimer(time.Millisecond * time.Duration(options.Timeout))
	)
	defer timer.Stop()

	for {
		select {
		case <-timer.C:
			return messages

		case ev := <-hc.consumer.Events():
			message := hc.handleEvent(ev, options)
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
				if msgCount >= options.BatchSize {
					return messages
				}
			}
		}
	}
}

func (hc *highLevelConsumer) PollBatch(options rdkafka.PollOptions) []rdkafka.Message {
	return hc.pollEvents(options)
}

func (hc *highLevelConsumer) StartConsume(partition int32, offsets []int64, _ int) error {
	hc.offs = offsets
	topicPartition := kafka.TopicPartition{
		Topic:     &hc.topic,
		Partition: partition,
		Offset:    (kafka.Offset)(offsets[0]), // offsets[0] is the earliest offset to be loaded
	}

	// assign will replace the current assignment, so append new topicPartition firstly
	hc.partitions = append(hc.partitions, topicPartition)
	return hc.consumer.Assign(hc.partitions)
}

func (hc *highLevelConsumer) StopConsume(_ int32) {
	if err := hc.consumer.Unassign(); err != nil {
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
