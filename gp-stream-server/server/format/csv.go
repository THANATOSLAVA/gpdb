package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	csvType = "csv"
	newLine = '\n'
)

type CSVAndTextFormat struct {
	formatter string
	location  int
}

func NewCSVAndTextFormat(option *shared.ConfigInputOption) *CSVAndTextFormat {
	return &CSVAndTextFormat{
		formatter: option.Format,
		location:  option.Location,
	}
}

func (csvtf *CSVAndTextFormat) GetFormat() string {
	return csvtf.formatter
}

func (csvtf *CSVAndTextFormat) GetFormatFunction() string {
	return ""
}

func (csvtf *CSVAndTextFormat) GetFormatOption() []string {
	return []string{}
}

func (csvtf *CSVAndTextFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	fdata = fpool.Get()
	switch csvtf.location {
	case kafkaconfig.DataLocationKey:
		fdata.Write(key)
	case kafkaconfig.DataLocationValue:
		fdata.Write(value)
	default:
		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", csvType, csvtf.location)
		return
	}
	fdata.buf = append(fdata.buf, newLine)
	return
}

// originFormatData here is used to benchmark tests
//func (csvtf *CSVAndTextFormat) originFormatData(key []byte, value []byte) (data []byte, err error) {
//	switch csvtf.location {
//	case kafkaconfig.DataLocationKey:
//		data = key
//	case kafkaconfig.DataLocationValue:
//		data = value
//	default:
//		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", csvType, csvtf.location)
//		return
//	}
//	data = append(data, '\n')
//	return
//}
