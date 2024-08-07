package parse

import (
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniForeignSourceDataFormat is corresponding to SourceDataFormat in proto
type OmniForeignSourceDataFormat struct {
	Avro      *OmniForeignSourceFormatAvro      `yaml:"avro,omitempty" mapstructure:"avro"`
	Binary    *OmniForeignSourceFormatBinary    `yaml:"binary,omitempty" mapstructure:"binary"`
	CSV       *OmniForeignSourceFormatCSV       `yaml:"csv,omitempty" mapstructure:"csv"`
	Delimited *OmniForeignSourceFormatDelimited `yaml:"delimited,omitempty" mapstructure:"delimited"`
	JSON      *OmniForeignSourceFormatJSON      `yaml:"json,omitempty" mapstructure:"json"`
	Custom    *OmniForeignSourceFormatCustom    `yaml:"custom,omitempty" mapstructure:"custom"`
	real      shared.SourceDataFormatter        // internal used
}

func (of *OmniForeignSourceDataFormat) getReal() shared.SourceDataFormatter {
	return of.real
}

// check verifies the fields and sets the default value if necessary.
// this function must be called after parsing.
func (of *OmniForeignSourceDataFormat) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniForeignSourceDataFormat check failed") }()
	if err = of.checkExactlyOne(); nil != err {
		return
	}
	switch {
	case nil != of.Avro:
		err = of.setRealByAvro()
	case nil != of.Binary:
		err = of.setRealByBinary()
	case nil != of.CSV:
		err = of.setRealByCSV()
	case nil != of.Delimited:
		err = of.setRealByDelimited()
	case nil != of.JSON:
		err = of.setRealByJSON()
	case nil != of.Custom:
		err = of.setRealByCustom()
	}
	return
}

func (of *OmniForeignSourceDataFormat) setRealByAvro() (err error) {
	avro := of.Avro
	options := &shared.AvroSourceDataFormatOpts{
		SourceColumnName:       avro.SourceColumnName,
		SchemaURL:              avro.SchemaURL,
		BytesToBase64:          avro.BytesToBase64,
		IgnoreDeserializeError: avro.IgnoreDeserializeError,
		SchemaPathOnGpdb:       avro.SchemaPathOnGpdb,
		SchemaCaOnGpdb:         avro.SchemaCaOnGpdb,
		SchemaCertOnGpdb:       avro.SchemaCertOnGpdb,
		SchemaKeyOnGpdb:        avro.SchemaKeyOnGpdb,
		SchemaMinTlsVersion:    avro.SchemaMinTlsVersion,
		ShadowPasswd:           avro.ShadowPasswd,
	}
	of.real, err = shared.NewAvroSourceDataFormat(options)
	return
}

func (of *OmniForeignSourceDataFormat) setRealByBinary() (err error) {
	of.real, err = shared.NewBinarySourceDataFormat(of.Binary.SourceColumnName)
	return
}

func (of *OmniForeignSourceDataFormat) setRealByCSV() (err error) {
	columns := batchToSharedColumns(of.CSV.Columns)
	csv := of.CSV
	opts := &shared.CSVSourceDataFormatOpts{
		Delimiter:         csv.Delimiter,
		Quote:             csv.Quote,
		Null:              csv.Null,
		Escape:            csv.Escape,
		ForceNotNull:      csv.ForceNotNull,
		NewLine:           csv.NewLine,
		FillMissingFields: csv.FillMissingFields,
		Header:            csv.Header,
	}
	of.real, err = shared.NewCSVSourceDataFormat(columns, opts)
	return
}

func (of *OmniForeignSourceDataFormat) setRealByDelimited() (err error) {
	columns := batchToSharedColumns(of.Delimited.Columns)
	delimiter := of.Delimited.Delimiter
	eol := of.Delimited.EolPrefix
	quote := of.Delimited.Quote
	escape := of.Delimited.Escape
	of.real, err = shared.NewDelimitedSourceDataFormat(columns, delimiter, eol, quote, escape)
	return
}

func (of *OmniForeignSourceDataFormat) setRealByJSON() (err error) {
	name, typ := of.JSON.getColumnFields()
	isJsonl := of.JSON.getIsJsonLines()
	newLine := of.JSON.getNewLine()
	if isJsonl && newLine == "" {
		newLine = "\n"
	}
	of.real, err = shared.NewJSONSourceDataFormat(name, typ, isJsonl, newLine)
	return
}

// custom params should be joined with ','
func (of *OmniForeignSourceDataFormat) setRealByCustom() (err error) {
	custom := of.Custom
	columns := batchToSharedColumns(custom.Columns)
	udfName := custom.Name
	udfParam := strings.Join(custom.Options, ",")
	of.real, err = shared.NewCustomSourceDataFormat(columns, udfName, udfParam)
	return
}

func (of *OmniForeignSourceDataFormat) checkExactlyOne() error {
	var count int
	if nil != of.Avro {
		count++
	}
	if nil != of.Binary {
		count++
	}
	if nil != of.CSV {
		count++
	}
	if nil != of.Delimited {
		count++
	}
	if nil != of.JSON {
		count++
	}
	if nil != of.Custom {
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

// OmniForeignSourceColumn is corresponding to IntermediateColumn in proto
type OmniForeignSourceColumn struct {
	Name string `yaml:"name,omitempty" mapstructure:"name"`
	Type string `yaml:"type,omitempty" mapstructure:"type"`
}

func batchToSharedColumns(input []*OmniForeignSourceColumn) []shared.Column {
	l := len(input)
	re := make([]shared.Column, l)
	for i, c := range input {
		re[i] = shared.Column{Name: c.Name, Type: c.Type}
	}
	return re
}
