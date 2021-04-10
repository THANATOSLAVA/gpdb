package kafkaload

import (
	"testing"

	"github.com/pivotal/gp-stream-server/utils/util"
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
