package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

const (
	jsonMagic = "NOSJ"
	jsonType  = "json"
)

type JSONFormat struct {
	location int
}

func NewJSONFormat(option *kafkaconfig.ConfigKafkaInputOption) *JSONFormat {
	return &JSONFormat{
		location: option.Location,
	}
}

func (jf *JSONFormat) GetFormat() string {
	return "CUSTOM"
}

func (jf *JSONFormat) GetFormatFunction() string {
	return "json_in"
}

func (jf *JSONFormat) GetFormatOption() []string {
	return []string{}
}

func (jf *JSONFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	return formatDataWithKV(fpool, jf.location, jsonType, key, value, jsonMagicByte)
}

var jsonMagicByte []byte

func init() {
	jsonMagicByte = []byte(jsonMagic)
}
