package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

const (
	avroMagic    = "ORVA"
	OptionLength = 63
	avroType     = "avro"
)

type AvroFormat struct {
	location int
}

func NewAvroFormat(option *kafkaconfig.ConfigKafkaInputOption) *AvroFormat {
	return &AvroFormat{
		location: option.Location,
	}
}

func (af *AvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (af *AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

func (af *AvroFormat) GetFormatOption() []string {
	return []string{}
}

func (af *AvroFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	return formatDataWithKV(fpool, af.location, avroType, key, value, avroMagicByte)
}

var avroMagicByte []byte

func init() {
	avroMagicByte = []byte(avroMagic)
}
