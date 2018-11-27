package format

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

type Format interface {
	GetFormat() string
	GetFormatFunction() string
	GetFormatOption() []string
	FormatData(key []byte, value []byte) []byte
}

func GetFormatOption(f Format) string {
	options := f.GetFormatOption()
	if len(options) == 0 {
		function := f.GetFormatFunction()
		if len(function) == 0 {
			return ""
		}
		return fmt.Sprintf("formatter='%s'", function)
	}
	return fmt.Sprintf("formatter='%s', %s", f.GetFormatFunction(), strings.Join(options, ","))
}

func NewFormat(option *kafkaconfig.ConfigKafkaInputOption) Format {
	if option == nil {
		return nil
	}

	var format Format
	switch option.Format {
	case "DELIMITED":
		format = NewDelimitedFormat(option)
	case "CSV":
		format = NewCSVAndTextFormat(option)
	case "AVRO":
		if option.AvroOption.SchemaURL != "" {
			format = NewConfluentAvroFormat(option)
		} else {
			format = NewAvroFormat(option)
		}
	case "JSON":
		format = NewJSONFormat(option)
	case "KEYVALUE":
		format = NewKeyValueFormat(option)
	case "BINARY":
		format = NewBinaryFormat(option)
	case "CUSTOM":
		format = NewCustomFormat(option)
	default:
		gplog.Fatal(nil, "%s formatter is not supported!", option.Format)
	}
	return format
}
