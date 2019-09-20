package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const (
	AvroMagic    string = "ORVA"
	OptionLength int    = 63
	avroType     string = "avro"
)

type AvroFormat struct {
	location int
}

func NewAvroFormat(option *kafkaconfig.ConfigKafkaInputOption) AvroFormat {
	format := AvroFormat{
		location: option.Location,
	}

	return format
}

func (format AvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (format AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

func (format AvroFormat) GetFormatOption() []string {
	return []string{}
}

func (format AvroFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	return baseFormatData(AvroMagic, format.location, avroType, key, value)
}
