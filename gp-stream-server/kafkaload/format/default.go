package format

import (
	"fmt"
	. "github.com/greenplum-db/gpss/kafkaload/common"
)

type DefaultFormat struct {
	formatter string
}

func NewDefaultFormat(config *Config) DefaultFormat {
	format := DefaultFormat{
		formatter: config.Kafka.Input.Format,
	}
	return format
}

func (format DefaultFormat) GetFormatter() string {
	return "CUSTOM"
}

func (format DefaultFormat) GetOption() string {
	return fmt.Sprintf("formatter='%s'", format.formatter)
}

func (format DefaultFormat) FormatData(data []byte) []byte {
	return data
}
