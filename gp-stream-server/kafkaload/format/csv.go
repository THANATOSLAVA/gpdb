package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const csvType string = "csv"

type CSVAndTextFormat struct {
	formatter string
	location  int
}

func NewCSVAndTextFormat(option *kafkaconfig.ConfigKafkaInputOption) CSVAndTextFormat {
	format := CSVAndTextFormat{
		formatter: option.Format,
		location:  option.Location,
	}
	return format
}

func (format CSVAndTextFormat) GetFormat() string {
	return format.formatter
}

func (format CSVAndTextFormat) GetFormatFunction() string {
	return ""
}

func (format CSVAndTextFormat) GetFormatOption() []string {
	return []string{}
}

func (format CSVAndTextFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	switch format.location {
	case kafkaconfig.DataLocationKey:
		data = key
	case kafkaconfig.DataLocationValue:
		data = value
	default:
		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", csvType, format.location)
		return
	}
	data = append(data, '\n')
	return
}
