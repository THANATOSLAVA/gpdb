package format

const (
	//csvType = "csv"
	newLine = '\n'
)

// CSVAndTextFormat handles csv and text format
type CSVAndTextFormat struct {
	formatter string
}

// NewCSVAndTextFormat creates CSVAndTextFormat instance
func NewCSVAndTextFormat(formatter string) *CSVAndTextFormat {
	return &CSVAndTextFormat{
		formatter: formatter,
	}
}

// GetFormat returns formatter name
func (csvtf *CSVAndTextFormat) GetFormat() string {
	return csvtf.formatter
}

// GetFormatFunction returns formatter UDF name
func (csvtf *CSVAndTextFormat) GetFormatFunction() string {
	return ""
}

// GetFormatOption returns formatter option strings
func (csvtf *CSVAndTextFormat) GetFormatOption() []string {
	return []string{}
}

// FormatData adds newline and writes it into FData
func (csvtf *CSVAndTextFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, errFPoolIsNil
	}
	fdata = fpool.Get()
	fdata.Write(input)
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
//		err = util.ErrWrapf(errUnknownDataLocation, "%s's location is: %v", csvType, csvtf.location)
//		return
//	}
//	data = append(data, '\n')
//	return
//}
