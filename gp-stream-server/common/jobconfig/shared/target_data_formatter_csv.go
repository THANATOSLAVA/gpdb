package shared

import "github.com/pkg/errors"

var _ TargetDataFormatter = (*CSVTargetDataFormat)(nil)

type CSVTargetDataFormatOpts struct {
	Delimiter  string
	Quote      string
	Null       string
	Escape     string
	NewLine    string
	Header     bool
	ForceQuote bool
}

// CSVTargetDataFormat is a CSV format
type CSVTargetDataFormat struct {
	Columns    []Column
	Delimiter  string
	Quote      string
	Null       string
	Escape     string
	NewLine    string
	Header     bool
	ForceQuote bool
}

// GetColumns returns Columns list
func (cf *CSVTargetDataFormat) GetColumns() []Column {
	return cf.Columns
}

func (cf *CSVTargetDataFormat) Validate() error {
	if cf.NewLine != "" {
		switch cf.NewLine {
		case "CR":
			fallthrough
		case "LF":
			fallthrough
		case "CRLF":
			return nil
		default:
			return errors.New("newline valid options: [CR, LF, CRLF]")
		}
	}
	return nil
}

// NewCSVTargetDataFormat returns a new CSV format
func NewCSVTargetDataFormat(columns []Column, opts *CSVTargetDataFormatOpts) (cf *CSVTargetDataFormat, err error) {
	if columns == nil {
		columns = make([]Column, 0)
	}
	format := &CSVTargetDataFormat{
		Columns:    columns,
		Delimiter:  opts.Delimiter,
		Quote:      opts.Quote,
		Null:       opts.Null,
		Escape:     opts.Escape,
		NewLine:    opts.NewLine,
		Header:     opts.Header,
		ForceQuote: opts.ForceQuote,
	}
	err = format.Validate()
	if err != nil {
		return nil, err
	}
	return format, nil
}
