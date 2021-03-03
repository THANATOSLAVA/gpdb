package kafkaload

import (
	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pkg/errors"
)

type KafkaConsumerBuilder struct {
	properties map[string]string
}

func NewKafkaConsumerBuilder(brokers string, properties map[string]string) *KafkaConsumerBuilder {
	if properties == nil {
		properties = make(map[string]string)
	}
	if v, ok := properties["sasl.kerberos.kinit.cmd"]; ok {
		if v == "" {
			properties["sasl.kerberos.kinit.cmd"] = "true"
		}
	}

	// The default value of queued.max.messages.kbytes in current librdkafka is 1048576
	// It is too aggressive for multiple partitions/consumers
	// So we set the property as 10240 if it is not configured by user
	// Note: the default value has been changed as 65536 in librdkafka 1.5.0+
	if _, ok := properties["queued.max.messages.kbytes"]; !ok {
		properties["queued.max.messages.kbytes"] = "10240"
	}

	properties["bootstrap.servers"] = brokers
	properties["enable.auto.commit"] = "false"
	properties["enable.partition.eof"] = "true"
	properties["enable.control.message"] = "true"
	return &KafkaConsumerBuilder{
		properties: properties,
	}
}

func (kcb *KafkaConsumerBuilder) NewMetadataConsumer() (*kafka.Consumer, error) {
	configMap := &kafka.ConfigMap{
		"group.id":           10003,
		"session.timeout.ms": 2000,
	}

	for k, v := range kcb.properties {
		if err := configMap.SetKey(k, v); err != nil {
			return nil, errors.Wrap(err, "failed to set kafka properties.")
		}
	}

	return kafka.NewConsumer(configMap)
}

func (kcb *KafkaConsumerBuilder) NewBatchConsumer(topic string) (*rdkafka.LegacyConsumer, error) {
	return rdkafka.NewLegacyBatchConsumer(kcb.properties, topic)
}
