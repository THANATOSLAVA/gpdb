package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const (
	BinaryMagic string = "ANIB"
	binaryType  string = "binary"
)

type BinaryFormat struct {
	location int
}

func NewBinaryFormat(option *kafkaconfig.ConfigKafkaInputOption) BinaryFormat {
	format := BinaryFormat{
		location: option.Location,
	}
	return format
}

func (format BinaryFormat) GetFormat() string {
	return "CUSTOM"
}

func (format BinaryFormat) GetFormatFunction() string {
	return "binary_in"
}

func (format BinaryFormat) GetFormatOption() []string {
	return []string{}
}

func (format BinaryFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	return baseFormatData(BinaryMagic, format.location, binaryType, key, value)
}
