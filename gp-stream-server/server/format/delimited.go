package format

import (
	"fmt"
)

const (
	DelimitedMagic = "ED"
	delimitedType  = "delimited"
)

type DelimitedFormat struct {
	delimiter string
}

func NewDelimitedFormat(delimiter string) *DelimitedFormat {
	return &DelimitedFormat{
		delimiter: delimiter,
	}
}

func (df *DelimitedFormat) GetFormat() string {
	return "CUSTOM"
}

func (df *DelimitedFormat) GetFormatFunction() string {
	return "delimited_in"
}

func (df *DelimitedFormat) GetFormatOption() []string {
	return []string{fmt.Sprintf("delimiter='%s'", df.delimiter)}
}

func (df *DelimitedFormat) GetFormatType() string {
	return "delimited"
}

func (df *DelimitedFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, delimitedMagicByte)
}

var delimitedMagicByte []byte

func init() {
	delimitedMagicByte = []byte(DelimitedMagic)
}
