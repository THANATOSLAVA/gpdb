package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

const (
	confluentAvroMagic = "RSVA"
	confluentAvroType  = "confluent_avro"
)

type ConfluentAvroFormat struct {
	schemaURL string
	location  int
}

func NewConfluentAvroFormat(option *kafkaconfig.ConfigKafkaInputOption) *ConfluentAvroFormat {
	return &ConfluentAvroFormat{
		schemaURL: option.AvroOption.SchemaURL,
		location:  option.Location,
	}
}

func (caf *ConfluentAvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (caf *ConfluentAvroFormat) GetFormatFunction() string {
	return "confluent_avro_in"
}

func (caf *ConfluentAvroFormat) GetFormatOption() []string {
	options := []string{}
	postfix := 0
	posStart := 0
	for posStart+64 < len(caf.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, caf.schemaURL[posStart:posStart+64]))
		posStart += 64
		postfix++
	}
	if posStart < len(caf.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, caf.schemaURL[posStart:len(caf.schemaURL)]))
	}
	return options
}

func (caf *ConfluentAvroFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	return formatDataWithKV(fpool, caf.location, confluentAvroType, key, value, confluentAvroMagicByte)
}

var confluentAvroMagicByte []byte

func init() {
	confluentAvroMagicByte = []byte(confluentAvroMagic)
}
