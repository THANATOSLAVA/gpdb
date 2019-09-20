package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const (
	ConfluentAvroMagic string = "RSVA"
	confluentAvroType  string = "confluent_avro"
)

type ConfluentAvroFormat struct {
	schemaURL string
	location  int
}

func NewConfluentAvroFormat(option *kafkaconfig.ConfigKafkaInputOption) ConfluentAvroFormat {
	format := ConfluentAvroFormat{
		schemaURL: option.AvroOption.SchemaURL,
		location:  option.Location,
	}

	return format
}

func (format ConfluentAvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (format ConfluentAvroFormat) GetFormatFunction() string {
	return "confluent_avro_in"
}
func (format ConfluentAvroFormat) GetFormatOption() []string {
	options := []string{}
	postfix := 0
	posStart := 0
	for posStart+64 < len(format.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, format.schemaURL[posStart:posStart+64]))
		posStart += 64
		postfix++
	}
	if posStart < len(format.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, format.schemaURL[posStart:len(format.schemaURL)]))
	}
	return options
}

func (format ConfluentAvroFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	return baseFormatData(ConfluentAvroMagic, format.location, confluentAvroType, key, value)
}
