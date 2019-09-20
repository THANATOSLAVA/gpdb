package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const (
	JSONMagic string = "NOSJ"
	jsonType  string = "json"
)

type JSONFormat struct {
	location int
}

func NewJSONFormat(option *kafkaconfig.ConfigKafkaInputOption) JSONFormat {
	format := JSONFormat{
		location: option.Location,
	}
	return format
}

func (format JSONFormat) GetFormat() string {
	return "CUSTOM"
}

func (format JSONFormat) GetFormatFunction() string {
	return "json_in"
}

func (format JSONFormat) GetFormatOption() []string {
	return []string{}
}

func (format JSONFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	return baseFormatData(JSONMagic, format.location, jsonType, key, value)
}
