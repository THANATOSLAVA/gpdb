package format

import (
	"fmt"
	"strings"
)

const (
	delimitedMagic = "ED"
)

// DelimitedFormat handles delimited format
type DelimitedFormat struct {
	delimiter string
	eolPrefix string
	escape    string
	quote     string
}

type DeliOptios struct {
	EolPrefix string
	QuoteStr  string
	EscapeStr string
}

// NewDelimitedFormat creates DelimitedFormat instance
func NewDelimitedFormat(delimiter string, eolPrefix string, quote string, escape string) *DelimitedFormat {
	return &DelimitedFormat{
		delimiter: delimiter,
		eolPrefix: eolPrefix,
		escape:    escape,
		quote:     quote,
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
	var options []string
	if df.delimiter != "" {
		options = append(options, fmt.Sprintf("delimiter='%s'", df.delimiter))
	}

	if df.eolPrefix != "" {
		options = append(options, fmt.Sprintf("eol_prefix='%s'", df.eolPrefix))
	}

	if df.escape != "" {
		str := transHex(df.escape)
		options = append(options, fmt.Sprintf("escape=E'%s'", str))
	}

	if df.quote != "" {
		escape, str := transHexForQuote(df.quote)
		escapeFlag := ""
		if escape {
			escapeFlag = "E"
		}

		options = append(options, fmt.Sprintf("quote=%s'%s'",
			escapeFlag, strings.Replace(str, `'`, `''`, -1)))
	}
	return options
}

// FormatData adds delimited header for input and writes it into FData
func (df *DelimitedFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, delimitedMagicByte)
}

var delimitedMagicByte []byte

func init() {
	delimitedMagicByte = []byte(delimitedMagic)
}

func (df *DelimitedFormat) GetDeliOptions() DeliOptios {
	return DeliOptios{df.eolPrefix, df.quote, df.escape}
}
