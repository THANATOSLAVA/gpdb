package kafkaload

import (
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

func TestNewKafkaConsumerBuilder(t *testing.T) {
	cases := []struct {
		inputProperties map[string]string
		consistency     string
		wantProperties  map[string]string
	}{
		{
			map[string]string{"sasl.kerberos.kinit.cmd": ""},
			"whatever",
			map[string]string{"sasl.kerberos.kinit.cmd": "true"},
		},
		{
			map[string]string{"sasl.kerberos.kinit.cmd": "echo"},
			"whatever",
			map[string]string{"sasl.kerberos.kinit.cmd": "echo"},
		},
		{
			map[string]string{"queued.max.messages.kbytes": "65536"},
			"whatever",
			map[string]string{"queued.max.messages.kbytes": "65536"},
		},
		{
			map[string]string{},
			"whatever",
			map[string]string{"queued.max.messages.kbytes": "10240"},
		},
		{
			map[string]string{"group.id": "gpsstest"},
			kafkaconfig.ConsistencyStrong,
			map[string]string{"group.id": "gpsstest", "enable.auto.commit": "true"},
		},
		{
			map[string]string{"group.id": "gpsstest"},
			kafkaconfig.ConsistencyNone,
			map[string]string{"group.id": "gpsstest", "enable.auto.commit": "true"},
		},
		{
			map[string]string{"group.id": "gpsstest"},
			kafkaconfig.ConsistencyAtLeast,
			map[string]string{"group.id": "gpsstest", "enable.auto.commit": "false"},
		},
		{
			map[string]string{"group.id": "gpsstest"},
			kafkaconfig.ConsistencyAtMost,
			map[string]string{"group.id": "gpsstest", "enable.auto.commit": "false"},
		},
		{
			map[string]string{},
			kafkaconfig.ConsistencyStrong,
			map[string]string{"enable.auto.commit": "false"},
		},
	}

	for i, c := range cases {
		got := NewKafkaConsumerBuilder("broker", c.inputProperties, c.consistency)
		if !checkSubProperties(c.wantProperties, got.properties) {
			t.Errorf("case %d: got : %+v != want: %+v\n", i, got.properties, c.wantProperties)
		}
	}
}

func TestNewKafkaConsumerBuilderDefault(t *testing.T) {
	broker := "broker"
	inputProperties := make(map[string]string)
	wantProperties := map[string]string{
		"bootstrap.servers":          broker,
		"enable.auto.commit":         "false",
		"enable.partition.eof":       "true",
		"enable.control.message":     "true",
		"queued.max.messages.kbytes": "10240",
	}
	got := NewKafkaConsumerBuilder(broker, inputProperties, kafkaconfig.ConsistencyEmpty)
	if !checkSubProperties(wantProperties, got.properties) {
		t.Errorf("test NewKafkaConsumerBuilder default value: got : %+v != want: %+v\n", got, wantProperties)
	}
}

func checkSubProperties(a, b map[string]string) bool {
	if len(a) > len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		if va != vb {
			return false
		}
	}
	return true
}
