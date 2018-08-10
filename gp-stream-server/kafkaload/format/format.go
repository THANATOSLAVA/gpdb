package format

import . "github.com/greenplum-db/gpss/kafkaload/common"

type Format interface {
	GetOption() string
	GetFormatter() string
	FormatData(data []byte) []byte
}

func NewFormat(config *Config) Format {

	var format Format
	switch config.Kafka.Input.Format {
	case "DELIMITED":
		format = NewDelimitedFormat(config)
	case "TEXT", "CSV":
		format = NewCSVAndTextFormat(config)
	case "AVRO":
		format = NewAvroFormat(config)
	case "JSON":
		format = NewJSONFormat(config)
	default:
		format = NewDefaultFormat(config)
	}
	return format
}
