package format

import (
	"github.com/greenplum-db/gpss/kafkaload/common"
)

type DefaultFormat struct {
	formatter string
	location  int
}

func NewDefaultFormat(option *common.FormatOption) DefaultFormat {
	format := DefaultFormat{
		formatter: option.Format,
		location:  option.Location,
	}
	return format
}

func (format DefaultFormat) GetFormat() string {
	return "CUSTOM"
}

func (format DefaultFormat) GetFormatFunction() string {
	return format.formatter
}

func (format DefaultFormat) GetFormatOption() []string {
	return []string{}
}

func (format DefaultFormat) FormatData(key []byte, value []byte) []byte {
	if format.location == common.DataLocationKey {
		return key
	}

	if format.location == common.DataLocationValue {
		return value
	}
	return nil
}
