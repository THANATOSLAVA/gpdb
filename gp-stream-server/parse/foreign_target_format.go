package parse

import (
	"errors"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniForeignTargetDataFormat is corresponding to TargetDataFormat in proto
type OmniForeignTargetDataFormat struct {
	CSV       *OmniForeignTargetFormatCSV       `yaml:"csv,omitempty" mapstructure:"csv"`
	Delimited *OmniForeignTargetFormatDelimited `yaml:"delimited,omitempty" mapstructure:"delimited"`
	JSON      *OmniForeignTargetFormatJSON      `yaml:"json,omitempty" mapstructure:"json"`
	Custom    *OmniForeignTargetFormatCustom    `yaml:"custom,omitempty" mapstructure:"custom"`
	real      shared.TargetDataFormatter        // internal used
}

func (format *OmniForeignTargetDataFormat) getReal() shared.TargetDataFormatter {
	return format.real
}

// check verifies the fields and sets the default value if necessary.
// this function must be called after parsing.
func (format *OmniForeignTargetDataFormat) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniForeignTargetDataFormat check failed") }()
	if err = format.checkExactlyOne(); nil != err {
		return
	}
	switch {
	case nil != format.CSV:
		err = format.setRealByCSV()
	case nil != format.JSON:
		err = format.setRealByJSON()
	default:
		return errors.New("format is not supported for foreign target yet")
	}
	return
}

func (format *OmniForeignTargetDataFormat) setRealByCSV() (err error) {
	csv := format.CSV
	var columns []shared.Column
	for _, column := range csv.Columns {
		columns = append(columns, shared.Column{Name: column.Name, Alias: column.Header})
	}
	opts := &shared.CSVTargetDataFormatOpts{
		Delimiter:  csv.Delimiter,
		Quote:      csv.Quote,
		Null:       csv.Null,
		Escape:     csv.Escape,
		NewLine:    csv.NewLine,
		Header:     csv.Header,
		ForceQuote: csv.ForceQuote,
	}
	format.real, err = shared.NewCSVTargetDataFormat(columns, opts)
	return
}

func (format *OmniForeignTargetDataFormat) setRealByJSON() (err error) {
	json := format.JSON
	var columns []shared.Column
	for _, column := range json.Columns {
		columns = append(columns, shared.Column{Name: column.Name, Alias: column.Key})
	}
	isJsonLines := json.GetIsJsonLines()
	newLine := json.GetNewLine()
	if isJsonLines && newLine == "" {
		newLine = "\n"
	}
	format.real, err = shared.NewJSONTargetDataFormat(columns, isJsonLines, newLine)
	return
}

func (format *OmniForeignTargetDataFormat) checkExactlyOne() error {
	var count int
	if nil != format.CSV {
		count++
	}
	if nil != format.Delimited {
		count++
	}
	if nil != format.JSON {
		count++
	}
	if nil != format.Custom {
		count++
	}
	if 0 == count {
		return errNoMemberExists
	}
	if 1 < count {
		return errMoreThanOneMemberExists
	}
	return nil
}
