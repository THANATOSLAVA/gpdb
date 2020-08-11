package format

const (
	avroMagic = "VA"
)

// AvroFormat handles avro format
type AvroFormat struct {
	bytesToBase64 bool
}

// NewAvroFormat creates AvroFormat instance
func NewAvroFormat(bytesToBase64 bool) *AvroFormat {
	return &AvroFormat{bytesToBase64}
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
	return options
}

// FormatData adds avro header for input and writes it into FData
func (af *AvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, avroMagicByte)
}

var avroMagicByte []byte

func init() {
	avroMagicByte = []byte(avroMagic)
}
