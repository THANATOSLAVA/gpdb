package format

import (
	"fmt"
)

const (
	customMagic = "UC"
)

// CustomFormat handles custom format
type CustomFormat struct {
	name    string
	options []string
}

// NewCustomFormat creates CustomFormat instance
func NewCustomFormat(name string, options []string) *CustomFormat {
	return &CustomFormat{
		name:    name,
		options: options,
	}
}

// GetFormat returns formatter name
func (bf *CustomFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (bf *CustomFormat) GetFormatFunction() string {
	return bf.name
}

// GetFormatOption returns formatter option strings
func (bf *CustomFormat) GetFormatOption() []string {
	opts := []string{
		fmt.Sprintf(`func_name="%s"`, bf.name),
	}
	return append(opts, bf.options...)
}

// FormatData adds custom header for input and writes it into FData
func (bf *CustomFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, customMagicByte)
}

var customMagicByte []byte

func init() {
	customMagicByte = []byte(customMagic)
}
