package kafkaload

import (
	"testing"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

func TestNewSharedConsumer(t *testing.T) {
	cases := []struct {
		topic           string
		inputProperties map[string]string
		err             error
	}{
		{
			"nogroup",
			map[string]string{},
			nil,
		},
		{
			"group",
			map[string]string{"group.id": "gpsstest"},
			nil,
		},
	}

	for i, c := range cases {
		builder := NewKafkaConsumerBuilder("broker", c.inputProperties, "")
		_, err := newSharedConsumer(c.topic, builder)
		if !util.ErrMessageContains(err, c.err) {
			t.Errorf("case %d: got err: %+v != want err: %+v\n", i, err, c.err)
		}
	}
}

func TestMultiCloseSharedConsumer(t *testing.T) {
	properties := map[string]string{}
	properties["group.id"] = "x"
	builder := NewKafkaConsumerBuilder("broker", properties, "")
	consumer, err := newSharedConsumer("test", builder)
	if err != nil {
		panic(err)
	}
	consumer.Close()
	assert.NotPanics(t, func() { consumer.Close() }, "multi close panic")
}
