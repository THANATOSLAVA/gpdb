package format

import . "github.com/greenplum-db/gpss/kafkaload/common"
import "github.com/greenplum-db/gp-common-go-libs/gplog"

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
	case "CSV":
		format = NewCSVAndTextFormat(config)
	case "AVRO":
		format = NewAvroFormat(config)
	case "JSON":
		format = NewJSONFormat(config)
	default:
		gplog.Fatal(nil, "%s formatter is not supported!", config.Kafka.Input.Format)
	}
	return format
}
