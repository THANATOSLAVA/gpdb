package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

const (
	binaryMagic = "ANIB"
	binaryType  = "binary"
)

type BinaryFormat struct {
	location int
}

func NewBinaryFormat(option *kafkaconfig.ConfigKafkaInputOption) *BinaryFormat {
	return &BinaryFormat{
		location: option.Location,
	}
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

func (bf *BinaryFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	return formatDataWithKV(fpool, bf.location, binaryType, key, value, binaryMagicByte)
}

var binaryMagicByte []byte

func init() {
	binaryMagicByte = []byte(binaryMagic)
}
