package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

const (
	DelimitedMagic = "ED"
	delimitedType  = "delimited"
)

type DelimitedFormat struct {
	delimiter string
}

func NewDelimitedFormat(option *shared.ConfigInputOption) *DelimitedFormat {
	return &DelimitedFormat{
		delimiter: option.DelimitedOption.Delimiter,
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
	return formatData(fpool, input, delimitedgMagicByte)
}

var delimitedgMagicByte []byte

func init() {
	delimitedgMagicByte = []byte(DelimitedMagic)
}
