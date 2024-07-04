package kafkaload

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMultiCloseMetadataConsumer(t *testing.T) {
	properties := map[string]string{}
	properties["group.id"] = "x"
	builder := NewKafkaConsumerBuilder("localhost", properties, "")
	consumer, err := builder.NewMetadataConsumer()
	if err != nil {
		panic(err)
	}
	consumer.Close()
	assert.NotPanics(t, func() { consumer.Close() }, "multi close panic")
}
