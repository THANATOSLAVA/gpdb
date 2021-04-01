package format

import "fmt"

const (
	avroMagic                 = "VA"
	avroStandaloneSchemaMagic = "SA"
)

// AvroFormat handles avro format
type AvroFormat struct {
	bytesToBase64          bool
	schemaPathOnGpdb       string
	ignoreDeserializeError bool
}

// NewAvroFormat creates AvroFormat instance
func NewAvroFormat(bytesToBase64 bool, schemaPathOnGpdb string, ignoreDeserializeError bool) *AvroFormat {
	return &AvroFormat{
		bytesToBase64:          bytesToBase64,
		schemaPathOnGpdb:       schemaPathOnGpdb,
		ignoreDeserializeError: ignoreDeserializeError,
	}
}

// GetFormat returns formatter name
func (af *AvroFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (af *AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

// GetFormatOption returns formatter option strings
func (af *AvroFormat) GetFormatOption() []string {
	var options []string

	if af.bytesToBase64 {
		options = append(options, "bytes_to_base64='1'")
	}
	if len(af.schemaPathOnGpdb) > 0 {
		options = append(options, fmt.Sprintf("schema_json_path='%s'", af.schemaPathOnGpdb))
	}
	if af.ignoreDeserializeError {
		options = append(options, "ignore_deserialize_error='1'")
	}
	return options
}

// FormatData adds avro header for input and writes it into FData
func (af *AvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	if len(af.schemaPathOnGpdb) > 0 {
		return formatData(fpool, input, avroStandaloneSchemaMagicByte)
	}
	return formatData(fpool, input, avroMagicByte)
}

var avroMagicByte []byte
var avroStandaloneSchemaMagicByte []byte

func init() {
	avroMagicByte = []byte(avroMagic)
	avroStandaloneSchemaMagicByte = []byte(avroStandaloneSchemaMagic)
}
