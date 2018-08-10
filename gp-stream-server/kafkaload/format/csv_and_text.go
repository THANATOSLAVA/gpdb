package format

import . "github.com/greenplum-db/gpss/kafkaload/common"

type CSVAndTextFormat struct {
	formatter string
}

func NewCSVAndTextFormat(config *Config) CSVAndTextFormat {
	format := CSVAndTextFormat{
		formatter: config.Kafka.Input.Format,
	}
	return format
}

func (format CSVAndTextFormat) GetFormatter() string {
	return format.formatter
}

func (format CSVAndTextFormat) GetOption() string {
	return ""
}

func (format CSVAndTextFormat) FormatData(data []byte) []byte {
	return append(data, '\n')
}
