package kafkaload

import (
	"sync"

	"github.com/confluentinc/confluent-kafka-go/kafka"
)

var _ kafkaMetadataConsumer = (*metadataConsumer)(nil)

type metadataConsumer struct {
	mu       sync.Mutex
	closed   bool
	consumer *kafka.Consumer
}

func (mc *metadataConsumer) Close() error {
	mc.mu.Lock()
	defer mc.mu.Unlock()
	if mc.closed {
		return nil
	}
	mc.closed = true
	return mc.consumer.Close()
}

func (mc *metadataConsumer) GetMetadata(topic *string, allTopics bool, timeoutMs int) (*kafka.Metadata, error) {
	return mc.consumer.GetMetadata(topic, allTopics, timeoutMs)
}

func (mc *metadataConsumer) QueryWatermarkOffsets(topic string, partition int32, timeoutMs int) (low, high int64, err error) {
	return mc.consumer.QueryWatermarkOffsets(topic, partition, timeoutMs)
}

func (mc *metadataConsumer) OffsetsForTimes(times []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error) {
	return mc.consumer.OffsetsForTimes(times, timeoutMs)
}
