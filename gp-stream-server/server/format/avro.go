package format

const (
	avroMagic    = "VA"
	OptionLength = 63
	avroType     = "avro"
)

type AvroFormat struct {
}

func NewAvroFormat() *AvroFormat {
	return &AvroFormat{}
}

func (af *AvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (af *AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

func (af *AvroFormat) GetFormatOption() []string {
	return []string{}
}

func (af *AvroFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, avroMagicByte)
}

var avroMagicByte []byte

func init() {
	avroMagicByte = []byte(avroMagic)
}
