package format

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pkg/errors"
)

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

func (format CSVAndTextFormat) FormatData(key []byte, value []byte) []byte {
	var data []byte
	switch format.location {
	case kafkaconfig.DataLocationKey:
		data = key
	case kafkaconfig.DataLocationValue:
		data = value
	default:
		gplog.Fatal(errors.Errorf("Unknown data location"), "")
	}

	return append(data, '\n')
}
