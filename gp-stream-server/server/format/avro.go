package format

const (
	avroMagic = "VA"
)

type AvroFormat struct {
	bytesToBase64 bool
}

func NewAvroFormat(bytesToBase64 bool) *AvroFormat {
	return &AvroFormat{bytesToBase64}
}

func (af *AvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (af *AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

func (af *AvroFormat) GetFormatOption() []string {
	var options []string

	if af.bytesToBase64 {
		options = append(options, "bytes_to_base64='1'")
	}
	return options
}

func (af *AvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, avroMagicByte)
}

var avroMagicByte []byte

func init() {
	avroMagicByte = []byte(avroMagic)
}
