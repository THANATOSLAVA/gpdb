package shared

import "github.com/pkg/errors"

var _ SourceDataFormatter = (*CSVSourceDataFormat)(nil)

type CSVSourceDataFormatOpts struct {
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

// CSVSourceDataFormat is a CSV format
type CSVSourceDataFormat struct {
	Columns           []Column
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

// GetColumns returns Columns list
func (cf *CSVSourceDataFormat) GetColumns() []Column {
	return cf.Columns
}

func (cf *CSVSourceDataFormat) Validate() error {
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

// NewCSVSourceDataFormat returns a new CSV format
func NewCSVSourceDataFormat(columns []Column, opts *CSVSourceDataFormatOpts) (cf *CSVSourceDataFormat, err error) {
	if columns == nil {
		columns = make([]Column, 0)
	}
	format := &CSVSourceDataFormat{
		Columns:           columns,
		Delimiter:         opts.Delimiter,
		Quote:             opts.Quote,
		Null:              opts.Null,
		Escape:            opts.Escape,
		ForceNotNull:      opts.ForceNotNull,
		NewLine:           opts.NewLine,
		FillMissingFields: opts.FillMissingFields,
		Header:            opts.Header,
		FormatJob:         opts.FormatJob,
	}
	err = format.Validate()
	if err != nil {
		return nil, err
	}
	return format, nil
}
