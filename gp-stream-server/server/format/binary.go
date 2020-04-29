package format

import "github.com/pivotal/gp-stream-server/common/jobconfig/shared"

const (
	binaryMagic = "IB"
	binaryType  = "binary"
)

type BinaryFormat struct {
}

func NewBinaryFormat(option *shared.ConfigInputOption) *BinaryFormat {
	return &BinaryFormat{}
}

func (bf *BinaryFormat) GetFormat() string {
	return "CUSTOM"
}

func (bf *BinaryFormat) GetFormatFunction() string {
	return "binary_in"
}

func (bf *BinaryFormat) GetFormatOption() []string {
	return []string{}
}

func (bf *BinaryFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, binaryMagicByte)
}

var binaryMagicByte []byte

func init() {
	binaryMagicByte = []byte(binaryMagic)
}
