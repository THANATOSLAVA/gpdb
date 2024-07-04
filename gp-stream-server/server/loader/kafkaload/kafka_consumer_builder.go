package kafkaload

import (
	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pkg/errors"
)

var useHighLevelConsumer bool

type KafkaConsumerBuilder struct {
	properties map[string]string
}

func NewKafkaConsumerBuilder(brokers string, properties map[string]string, consistency string) *KafkaConsumerBuilder {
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

	// configure or override enable.auto.commit property
	if _, ok := properties["group.id"]; ok {
		useHighLevelConsumer = true
		switch consistency {
		case shared.ConsistencyAtLeast:
			fallthrough
		case shared.ConsistencyAtMost:
			properties["enable.auto.commit"] = "false"
		default:
			properties["enable.auto.commit"] = "true"
		}
	} else {
		useHighLevelConsumer = false
		properties["enable.auto.commit"] = "false"
	}

	properties["bootstrap.servers"] = brokers
	properties["enable.partition.eof"] = "true"
	properties["enable.control.message"] = "true"
	return &KafkaConsumerBuilder{
		properties: properties,
	}
}

func (kcb *KafkaConsumerBuilder) NewMetadataConsumer() (*metadataConsumer, error) {
	configMap := &kafka.ConfigMap{
		"group.id":           10003,
		"session.timeout.ms": 2000,
	}

	for k, v := range kcb.properties {
		if err := configMap.SetKey(k, v); err != nil {
			return nil, errors.Wrap(err, "failed to set kafka properties.")
		}
	}
	consumer, err := kafka.NewConsumer(configMap)
	if err != nil {
		return nil, err
	}
	return &metadataConsumer{
		closed:   false,
		consumer: consumer,
	}, nil
}

func (kcb *KafkaConsumerBuilder) NewBatchConsumer(topic string) (*rdkafka.LegacyConsumer, error) {
	return rdkafka.NewLegacyBatchConsumer(kcb.properties, topic)
}

func (kcb *KafkaConsumerBuilder) NewHighLevelConsumer() (*kafka.Consumer, error) {
	configMap := &kafka.ConfigMap{}

	for k, v := range kcb.properties {
		if err := configMap.SetKey(k, v); err != nil {
			return nil, errors.Wrap(err, "failed to set kafka properties.")
		}
	}

	// go.events.channel.enable can't be configured as string, so set it as true by default
	if err := configMap.SetKey("go.events.channel.enable", true); err != nil {
		return nil, errors.Wrap(err, "failed to set go.events.channel.enable kafka properties.")
	}
	// to make committed offset correct, we should set go.events.channel.size to 0 if enable.auto.commit is true
	if v, ok := kcb.properties["enable.auto.commit"]; ok {
		if v == "true" {
			if err := configMap.SetKey("go.events.channel.size", 0); err != nil {
				return nil, errors.Wrap(err, "failed to set go.events.channel.size kafka properties.")
			}
		}
	}
	return kafka.NewConsumer(configMap)
}
