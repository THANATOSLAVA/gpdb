package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const (
	DelimitedMagic string = "ILED"
	delimitedType  string = "delimited"
)

type DelimitedFormat struct {
	delimiter string
	location  int
}

func NewDelimitedFormat(option *kafkaconfig.ConfigKafkaInputOption) DelimitedFormat {
	format := DelimitedFormat{
		delimiter: option.DelimitedOption.Delimiter,
		location:  option.Location,
	}
	return format
}

func (format DelimitedFormat) GetFormat() string {
	return "CUSTOM"
}

func (format DelimitedFormat) GetFormatFunction() string {
	return "delimited_in"
}

func (format DelimitedFormat) GetFormatOption() []string {
	return []string{fmt.Sprintf("delimiter='%s'", format.delimiter)}
}

func (format DelimitedFormat) GetFormatType() string {
	return "delimited"
}

func (format DelimitedFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	return baseFormatData(DelimitedMagic, format.location, delimitedType, key, value)
}
