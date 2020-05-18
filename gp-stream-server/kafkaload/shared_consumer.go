package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
)

var (
	defaultBatchSize = 200
)

// sharedConsumer is a kafka consumer wrapper that can be shared by multiple
// workers for different partitions. To achieve best performance, only share
// between partitions that has no common leader broker.
type sharedConsumer struct {
	consumer   *kafka.LegacyConsumer
	partitions map[int32]*kafka.MessageContainer
}

// newSharedConsumer creates a sharedConsumer instance.
func newSharedConsumer(topic string, brokers string, properties map[string]string) (*sharedConsumer, error) {
	configMap := &kafka.ConfigMap{
		"bootstrap.servers":    brokers,
		"session.timeout.ms":   2000,
		"enable.auto.commit":   false,
		"enable.partition.eof": true,
	}

	for k, v := range properties {
		if k == "sasl.kerberos.kinit.cmd" && v == "" {
			v = "true"
		}

		if err := configMap.SetKey(k, v); err != nil {
			gplog.Error("failed to set kafka properties. %v+", err)
		}
	}

	consumer, err := kafka.NewLegacyBatchConsumer(configMap, topic)
	if err != nil {
		return nil, err
	}
	return &sharedConsumer{
		consumer:   consumer,
		partitions: make(map[int32]*kafka.MessageContainer),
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
func (sc *sharedConsumer) PollBatch(partition int32, timeout int) []kafka.Event {
	mc := sc.partitions[partition]
	events := sc.consumer.PollBatch(partition, timeout, sc.partitions[partition])
	mc.Putback()
	return events
}

// StartConsume starts consuming from a partition. Can be called for different
// partitions.
func (sc *sharedConsumer) StartConsume(partition int32, offset int64) error {
	sc.partitions[partition] = kafka.NewMessageContainer(defaultBatchSize)
	return sc.consumer.ConsumeStart(partition, kafka.Offset(offset))
}

// StopConsume stops consuming from a partition. This must be paired with the
// same partition in StartConsume.
func (sc *sharedConsumer) StopConsume(partition int32) {
	sc.consumer.ConsumeStop(partition)
}
