package kafkaload

import (
	"testing"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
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
		builder := NewKafkaConsumerBuilder("broker", c.inputProperties)
		got, err := newHighLevelConsumer(c.topic, builder)
		if !util.ErrMessageContains(err, c.err) {
			t.Errorf("case %d: got err: %+v != want err: %+v\n", i, err, c.err)
		}
		if err == nil && got.topic != c.topic {
			t.Errorf("case %d: got topic: %+v != want topic: %+v\n", i, got.topic, c.topic)
		}
	}
}
