package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	customType = "custom"
)

type CustomFormat struct {
	formatter string
	params    string
	location  int
}

func NewCustomFormat(option *shared.ConfigInputOption) *CustomFormat {
	return &CustomFormat{
		formatter: option.CustomOption.Name,
		params:    option.CustomOption.ParamStr,
		location:  option.Location,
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

func (cf *CustomFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	fdata = fpool.Get()
	switch cf.location {
	case kafkaconfig.DataLocationKey:
		fdata.Write(key)
	case kafkaconfig.DataLocationValue:
		fdata.Write(value)
	default:
		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", customType, cf.location)
	}
	return
}
