package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

const (
	customType = "custom"
)

type CustomFormat struct {
	formatter string
	params    string
}

func NewCustomFormat(option *shared.ConfigInputOption) *CustomFormat {
	return &CustomFormat{
		formatter: option.CustomOption.Name,
		params:    option.CustomOption.ParamStr,
	}
}

func (cf *CustomFormat) GetFormat() string {
	return "CUSTOM"
}

func (cf *CustomFormat) GetFormatFunction() string {
	return cf.formatter
}

func (cf *CustomFormat) GetFormatOption() []string {
	return []string{cf.params}
}

func (cf *CustomFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	fdata = fpool.Get()
	fdata.Write(input)
	return
}
