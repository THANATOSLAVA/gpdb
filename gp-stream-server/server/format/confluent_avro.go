package format

import (
	"fmt"
)

const (
	confluentAvroMagic = "AC"
)

// ConfluentAvroFormat handles avro format using schema registry
type ConfluentAvroFormat struct {
	schemaURL              string
	bytesToBase64          bool
	ignoreDeserializeError bool
}

// NewConfluentAvroFormat creates ConfluentAvroFormat instance
func NewConfluentAvroFormat(schemaURL string, bytesToBase64 bool, ignoreDeserializeError bool) *ConfluentAvroFormat {
	return &ConfluentAvroFormat{
		schemaURL:              schemaURL,
		bytesToBase64:          bytesToBase64,
		ignoreDeserializeError: ignoreDeserializeError,
	}
}

// GetFormat returns formatter name
func (caf *ConfluentAvroFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (caf *ConfluentAvroFormat) GetFormatFunction() string {
	return "confluent_avro_in"
}

// GetFormatOption returns formatter option strings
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

	if caf.bytesToBase64 {
		options = append(options, "bytes_to_base64='1'")
	}

	if caf.ignoreDeserializeError {
		options = append(options, "ignore_deserialize_error='1'")
	}
	return options
}

// FormatData adds confluent avro header for input and writes it into FData
func (caf *ConfluentAvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, confluentAvroMagicByte)
}

var confluentAvroMagicByte []byte

func init() {
	confluentAvroMagicByte = []byte(confluentAvroMagic)
}
