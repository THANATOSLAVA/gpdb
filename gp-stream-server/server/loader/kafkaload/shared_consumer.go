package kafkaload

import (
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
}

// newSharedConsumer creates a sharedConsumer instance.
func newSharedConsumer(topic string, brokers string, properties map[string]string) (*sharedConsumer, error) {
	if properties == nil {
		properties = make(map[string]string)
	}
	properties["bootstrap.servers"] = brokers
	properties["enable.auto.commit"] = "false"
	properties["enable.partition.eof"] = "true"

	for k, v := range properties {
		if k == "sasl.kerberos.kinit.cmd" && v == "" {
			properties[k] = "true"
		}
	}

	consumer, err := rdkafka.NewLegacyBatchConsumer(properties, topic)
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

// PollBatch polls messages of a parition from consumer. Special EOF message is included.
func (sc *sharedConsumer) PollBatch(partition int32, timeout int) []rdkafka.Message {
	mc := sc.partitions[partition]
	events := sc.consumer.PollBatch(partition, timeout, sc.partitions[partition])
	mc.Putback()
	return events
}

// StartConsume starts consuming from a partition. Can be called for different
// partitions.
func (sc *sharedConsumer) StartConsume(partition int32, offset int64) error {
	sc.partitions[partition] = rdkafka.NewMessageContainer(defaultBatchSize)
	return sc.consumer.ConsumeStart(partition, offset)
}

// StopConsume stops consuming from a partition. This must be paired with the
// same partition in StartConsume.
func (sc *sharedConsumer) StopConsume(partition int32) {
	sc.consumer.ConsumeStop(partition)
}
