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
	schemaCaOnGpdb         string
	schemaCertOnGpdb       string
	schemaKeyOnGpdb        string
	schemaMinTlsVersion    string
}

type ConfluentAvroFormatOpts struct {
	SchemaURL              string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaCaOnGpdb         string
	SchemaCertOnGpdb       string
	SchemaKeyOnGpdb        string
	SchemaMinTlsVersion    string
}

// NewConfluentAvroFormat creates ConfluentAvroFormat instance
func NewConfluentAvroFormat(opts *ConfluentAvroFormatOpts) *ConfluentAvroFormat {
	return &ConfluentAvroFormat{
		schemaURL:              opts.SchemaURL,
		bytesToBase64:          opts.BytesToBase64,
		ignoreDeserializeError: opts.IgnoreDeserializeError,
		schemaCaOnGpdb:         opts.SchemaCaOnGpdb,
		schemaCertOnGpdb:       opts.SchemaCertOnGpdb,
		schemaKeyOnGpdb:        opts.SchemaKeyOnGpdb,
		schemaMinTlsVersion:    opts.SchemaMinTlsVersion,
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

	if len(caf.schemaCaOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_ca_path='%s'", caf.schemaCaOnGpdb))
	}
	if len(caf.schemaCertOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_cert_path='%s'", caf.schemaCertOnGpdb))
	}
	if len(caf.schemaKeyOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_key_path='%s'", caf.schemaKeyOnGpdb))
	}
	if len(caf.schemaMinTlsVersion) > 0 {
		options = append(options, fmt.Sprintf("schema_min_tls='%s'", caf.schemaMinTlsVersion))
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
