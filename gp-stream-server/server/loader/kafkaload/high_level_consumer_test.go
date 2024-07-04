package kafkaload

import (
	"testing"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestNewHighLevelConsumer(t *testing.T) {
	cases := []struct {
		topic           string
		inputProperties map[string]string
		err             error
	}{
		{
			"nogroup",
			map[string]string{},
			errors.New("Required property group.id not set"),
		},
		{
			"nogroup",
			nil,
			errors.New("Required property group.id not set"),
		},
		{
			"group",
			map[string]string{"group.id": "gpsstest"},
			nil,
		},
	}

	for i, c := range cases {
		builder := NewKafkaConsumerBuilder("localhost", c.inputProperties, "")
		got, err := newHighLevelConsumer(c.topic, builder)
		if !util.ErrMessageContains(err, c.err) {
			t.Errorf("case %d: got err: %+v != want err: %+v\n", i, err, c.err)
		}
		if err == nil && got.topic != c.topic {
			t.Errorf("case %d: got topic: %+v != want topic: %+v\n", i, got.topic, c.topic)
		}
	}
}

func TestHandleEvent(t *testing.T) {
	msg, rdmsg := newNormalMsg()
	ctrl, rdctrl := newNormalMsg()
	ctrl.TopicPartition.Error = errors.New("control msg")
	rdctrl.Err = rdkafka.ErrControlMessage
	eof, rdEof := newEofMsg()
	builder := NewKafkaConsumerBuilder("localhost", map[string]string{}, "")
	consumer, _ := newHighLevelConsumer("topic", builder)

	cases := []struct {
		event   kafka.Event
		message *rdkafka.Message
	}{
		{
			msg,
			rdmsg,
		},
		{
			ctrl,
			rdctrl,
		},
		{
			eof,
			rdEof,
		},
	}
	for i, c := range cases {
		got := consumer.handleEvent(c.event, rdkafka.PollOptions{})
		if !checkMessage(got, c.message) {
			t.Errorf("case %d: got msg: %+v != want msg: %+v\n", i, got, c.message)
		}
	}
}

func newEofMsg() (kafka.PartitionEOF, *rdkafka.Message) {
	topic := "topic"
	topicPartition := kafka.PartitionEOF{
		Topic:     &topic,
		Partition: 0,
		Offset:    1,
	}
	rdmsg := &rdkafka.Message{
		Topic:     &topic,
		Partition: 0,
		Offset:    1,
		Err:       rdkafka.ErrPartitionEOF,
	}
	return topicPartition, rdmsg
}

func newNormalMsg() (*kafka.Message, *rdkafka.Message) {
	topic := "topic"
	key := []byte("key")
	value := []byte("value")
	msg := &kafka.Message{
		TopicPartition: kafka.TopicPartition{
			Topic:     &topic,
			Partition: 0,
			Offset:    0,
		},
		Key:   key,
		Value: value,
	}
	rdmsg := &rdkafka.Message{
		Topic:     &topic,
		Partition: 0,
		Offset:    0,
		Key:       key,
		Value:     value,
		Err:       rdkafka.NoError,
	}
	return msg, rdmsg
}

func checkMessage(msg1, msg2 *rdkafka.Message) bool {
	if *(msg1.Topic) != *(msg2.Topic) || msg1.Partition != msg2.Partition ||
		msg1.Offset != msg2.Offset || msg1.Err != msg2.Err {
		return false
	}
	if len(msg1.Key) != len(msg2.Key) || len(msg1.Value) != len(msg2.Value) {
		return false
	}
	for i, v := range msg1.Key {
		if v != msg2.Key[i] {
			return false
		}
	}
	for i, v := range msg1.Value {
		if v != msg2.Value[i] {
			return false
		}
	}
	return true
}

func TestMultiCloseHighLevelConsumer(t *testing.T) {
	properties := map[string]string{}
	properties["group.id"] = "x"
	builder := NewKafkaConsumerBuilder("localhost", properties, "")
	consumer, err := newHighLevelConsumer("test", builder)
	if err != nil {
		panic(err)
	}
	consumer.Close()
	assert.NotPanics(t, func() { consumer.Close() }, "multi close panic")
}
