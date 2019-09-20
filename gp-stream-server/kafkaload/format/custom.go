package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

type DefaultFormat struct {
	formatter string
	params    string
	location  int
}

func NewCustomFormat(option *kafkaconfig.ConfigKafkaInputOption) DefaultFormat {
	format := DefaultFormat{
		formatter: option.CustomOption.Name,
		params:    option.CustomOption.ParamStr,
		location:  option.Location,
	}
	return format
}

func (format DefaultFormat) GetFormat() string {
	return "CUSTOM"
}

func (format DefaultFormat) GetFormatFunction() string {
	return format.formatter
}

func (format DefaultFormat) GetFormatOption() []string {
	return []string{format.params}
}

func (format DefaultFormat) FormatData(key []byte, value []byte) ([]byte, error) {
	if format.location == kafkaconfig.DataLocationKey {
		return key, nil
	}

	if format.location == kafkaconfig.DataLocationValue {
		return value, nil
	}
	return nil, nil
}
