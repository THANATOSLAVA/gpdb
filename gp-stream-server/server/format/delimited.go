package format

import (
	"fmt"
)

const (
	delimitedMagic = "ED"
)

// DelimitedFormat handles delimited format
type DelimitedFormat struct {
	delimiter string
}

// NewDelimitedFormat creates DelimitedFormat instance
func NewDelimitedFormat(delimiter string) *DelimitedFormat {
	return &DelimitedFormat{
		delimiter: delimiter,
	}
}

// GetFormat returns formatter name
func (df *DelimitedFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (df *DelimitedFormat) GetFormatFunction() string {
	return "delimited_in"
}

// GetFormatOption returns formatter option strings
func (df *DelimitedFormat) GetFormatOption() []string {
	return []string{fmt.Sprintf("delimiter='%s'", df.delimiter)}
}

// FormatData adds delimited header for input and writes it into FData
func (df *DelimitedFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, delimitedMagicByte)
}

var delimitedMagicByte []byte

func init() {
	delimitedMagicByte = []byte(delimitedMagic)
}
