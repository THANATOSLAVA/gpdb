package kafkaload

import (
	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
)

var (
	defaultBatchSize = 200
)

// sharedConsumer is a kafka consumer wrapper that can be shared by multiple
// workers for different partitions. To achieve best performance, only share
// between partitions that has no common leader broker.
type sharedConsumer struct {
	consumer   *rdkafka.LegacyConsumer
	partitions map[int32]*rdkafka.MessageContainer
	offs       []int64
}

// newSharedConsumer creates a sharedConsumer instance.
func newSharedConsumer(topic string, builder *KafkaConsumerBuilder) (*sharedConsumer, error) {
	consumer, err := builder.NewBatchConsumer(topic)
	if err != nil {
		return nil, err
	}
	return &sharedConsumer{
		consumer:   consumer,
		partitions: make(map[int32]*rdkafka.MessageContainer),
	}, nil
}

// Close releases all related C resources.
// Must be called after StopConsume for every partition, or it will hang.
func (sc *sharedConsumer) Close() error {
	for _, mc := range sc.partitions {
		mc.Destroy()
	}
	sc.partitions = nil
	return sc.consumer.Close()
}

// PollBatch polls messages of a partition from consumer. Special EOF message is included.
func (sc *sharedConsumer) PollBatch(partition int32, timeout int) []rdkafka.Message {
	mc := sc.partitions[partition]
	events := sc.consumer.PollBatch(partition, timeout, sc.partitions[partition])
	mc.Putback()
	batchSize := defaultBatchSize
	le := len(events)
	lo := len(sc.offs)
	// if the event offset is less than the last offs in history
	// set the batchsize as min(defaultBatchSize, remained_size_to_next_offs)
	if le > 0 && lo > 0 && events[le-1].Offset < sc.offs[lo-1] {
		lastEventOff := events[le-1].Offset
		for _, off := range sc.offs {
			if lastEventOff+1 < off {
				batchSize = int(off - 1 - lastEventOff)
				if batchSize > defaultBatchSize {
					batchSize = defaultBatchSize
				}
				break
			}
		}
	}
	_ = mc.ResetContainerSize(batchSize)
	return events
}

// StartConsume starts consuming from a partition. Can be called for different
// partitions.
func (sc *sharedConsumer) StartConsume(partition int32, offsets []int64) error {
	sc.offs = offsets
	mc := rdkafka.NewMessageContainer(defaultBatchSize)
	if len(offsets) > 1 {
		batchSize := int(offsets[1] - offsets[0])
		if batchSize > defaultBatchSize {
			batchSize = defaultBatchSize
		}
		err := mc.ResetContainerSize(batchSize)
		if err != nil {
			return err
		}
	}
	sc.partitions[partition] = mc
	return sc.consumer.ConsumeStart(partition, offsets[0])
}

// StopConsume stops consuming from a partition. This must be paired with the
// same partition in StartConsume.
func (sc *sharedConsumer) StopConsume(partition int32) {
	sc.consumer.ConsumeStop(partition)
}

// OffsetCommit sync commits partition offset
func (sc *sharedConsumer) OffsetCommit(offsets []kafka.TopicPartition) error {
	return nil
}

func (hc *sharedConsumer) GetCommittedOffsets(partitions []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error) {
	return nil, nil
}
