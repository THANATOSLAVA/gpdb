package format

import (
	"fmt"
	"strings"
)

const (
	//csvType = "csv"
	newLine = '\n'
)

type CSVFormatOpts struct {
	Delimiter         string
	Quote             string
	Null              string
	Escape            string
	ForceNotNull      string
	NewLine           string
	FillMissingFields bool
	Header            bool
	FormatJob         string
}

// CSVAndTextFormat handles csv and text format
type CSVAndTextFormat struct {
	formatter string
	options   *CSVFormatOpts
}

// NewCSVAndTextFormat creates CSVAndTextFormat instance
func NewCSVAndTextFormat(formatter string, options *CSVFormatOpts) *CSVAndTextFormat {
	return &CSVAndTextFormat{
		formatter: formatter,
		options:   options,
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

func transHex(in string) string {
	c := in[0]
	s := fmt.Sprintf("\\x%x", c)
	return s

}

func transHexForQuote(in string) (bool, string) {
	if in == "'" {
		return false, in
	} else {
		c := in[0]
		s := fmt.Sprintf("\\x%x", c)
		return true, s
	}

}

// GetFormatOption returns formatter option strings
func (csvtf *CSVAndTextFormat) GetFormatOption() []string {
	var options []string

	if csvtf.options.Header {
		options = append(options, "header")
	}

	if csvtf.options.Quote != "" {
		escape, str := transHexForQuote(csvtf.options.Quote)
		escapeFlag := ""
		if escape {
			escapeFlag = "E"
		}

		options = append(options, fmt.Sprintf("quote as %s'%s'",
			escapeFlag, strings.Replace(str, `'`, `''`, -1)))
	}

	if csvtf.options.Delimiter != "" {
		str := transHex(csvtf.options.Delimiter)

		options = append(options, fmt.Sprintf("delimiter as E'%s'", str))
	}

	if csvtf.options.Null != "" {
		options = append(options, fmt.Sprintf("null as '%s'", csvtf.options.Null))
	}

	if csvtf.options.ForceNotNull != "" {
		options = append(options, fmt.Sprintf("force not null  %s", csvtf.options.ForceNotNull))
	}

	if csvtf.options.Escape != "" {
		str := transHex(csvtf.options.Escape)

		options = append(options, fmt.Sprintf("escape as E'%s'", str))
	}

	if csvtf.options.NewLine != "" {
		options = append(options, fmt.Sprintf("newline  '%s'", csvtf.options.NewLine))
	}

	if csvtf.options.FillMissingFields {
		options = append(options, "fill missing fields")
	}

	return options
}

func TransToPrintableNewline(in string) string {
	switch in {
	case "LF":
		return "\n"
	case "CR":
		return "\r"
	case "CRLF":
		return "\r\n"
	case "":
		return string(newLine)
	default:
		return in
	}
}

// FormatData adds newline and writes it into FData
func (csvtf *CSVAndTextFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, errFPoolIsNil
	}
	fdata = fpool.Get()
	fdata.Write(input)
	//if there is not a newline in the end of data file, we need to add one to prevent data concatenation between two files
	if csvtf.options.FormatJob != "dataAPI" {
		hasNewLine := false
		strNewLine := TransToPrintableNewline(csvtf.options.NewLine)

		if len(input) >= len(strNewLine) {
			eof := input[len(input)-len(strNewLine):]
			if string(eof) == strNewLine {
				hasNewLine = true
			}
		}

		if !hasNewLine {
			fdata.buf = append(fdata.buf, strNewLine...)
		}
	}
	return
}

func (csvtf *CSVAndTextFormat) GetCsvOptions() *CSVFormatOpts {
	return csvtf.options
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
