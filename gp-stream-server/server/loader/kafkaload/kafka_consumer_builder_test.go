package kafkaload

import (
	"testing"
)

func TestNewKafkaConsumerBuilder(t *testing.T) {
	cases := []struct {
		inputProperties map[string]string
		wantProperties  map[string]string
	}{
		{
			map[string]string{"sasl.kerberos.kinit.cmd": ""},
			map[string]string{"sasl.kerberos.kinit.cmd": "true"},
		},
		{
			map[string]string{"sasl.kerberos.kinit.cmd": "echo"},
			map[string]string{"sasl.kerberos.kinit.cmd": "echo"},
		},
		{
			map[string]string{"queued.max.messages.kbytes": "65536"},
			map[string]string{"queued.max.messages.kbytes": "65536"},
		},
		{
			map[string]string{},
			map[string]string{"queued.max.messages.kbytes": "10240"},
		},
		{
			map[string]string{"group.id": "gpsstest"},
			map[string]string{"group.id": "gpsstest"},
		},
	}

	for i, c := range cases {
		got := NewKafkaConsumerBuilder("broker", c.inputProperties)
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
	got := NewKafkaConsumerBuilder(broker, inputProperties)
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
