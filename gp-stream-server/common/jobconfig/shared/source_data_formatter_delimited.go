package shared

import "github.com/pkg/errors"

var _ SourceDataFormatter = (*DelimitedSourceDataFormat)(nil)

// DelimitedSourceDataFormat is a format with a delimiter
type DelimitedSourceDataFormat struct {
	Columns   []Column
	Delimiter string
	EolPrefix string
	Escape    string
	Quote     string
}

// GetColumns returns Columns list
func (format *DelimitedSourceDataFormat) GetColumns() []Column {
	return format.Columns
}

// NewDelimitedSourceDataFormat returns a new delimited format
func NewDelimitedSourceDataFormat(columns []Column, delimiter string, eol string, quote string, escape string) (df *DelimitedSourceDataFormat, err error) {
	if delimiter == "" {
		err = errors.Errorf("Delimited formatter need 'DELIMITER' config")
	} else {
		// when parse v2 config, if columns is empty, the columns we get here will be nil
		// but when parsing v3 config, will get a slice which length is 0
		// this will cause the test case fail when we try to compare v2 and v3 config, even they are same
		if columns == nil {
			columns = []Column{}
		}
		df = &DelimitedSourceDataFormat{
			Columns:   columns,
			Delimiter: delimiter,
			EolPrefix: eol,
			Escape:    escape,
			Quote:     quote,
		}
	}
	return
}
