package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
)

const (
	DelimitedMagic = "ILED"
	delimitedType  = "delimited"
)

type DelimitedFormat struct {
	delimiter string
	location  int
}

func NewDelimitedFormat(option *kafkaconfig.ConfigKafkaInputOption) *DelimitedFormat {
	return &DelimitedFormat{
		delimiter: option.DelimitedOption.Delimiter,
		location:  option.Location,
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

func (df *DelimitedFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	return formatDataWithKV(fpool, df.location, delimitedType, key, value, delimitedgMagicByte)
}

var delimitedgMagicByte []byte

func init() {
	delimitedgMagicByte = []byte(DelimitedMagic)
}
