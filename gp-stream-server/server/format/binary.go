package format

const (
	binaryMagic = "IB"
)

// BinaryFormat handles binary format
type BinaryFormat struct {
}

// NewBinaryFormat creates BinaryFormat instance
func NewBinaryFormat() *BinaryFormat {
	return &BinaryFormat{}
}

// GetFormat returns formatter name
func (bf *BinaryFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (bf *BinaryFormat) GetFormatFunction() string {
	return "binary_in"
}

// GetFormatOption returns formatter option strings
func (bf *BinaryFormat) GetFormatOption() []string {
	return []string{}
}

// FormatData adds binary header for input and writes it into FData
func (bf *BinaryFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, binaryMagicByte)
}

var binaryMagicByte []byte

func init() {
	binaryMagicByte = []byte(binaryMagic)
}
