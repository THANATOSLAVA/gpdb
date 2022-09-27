package parse

import (
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniSourceDataFormat is corresponding to SourceDataFormat in proto
type OmniSourceDataFormat struct {
	Avro      *OmniFormatAvro            `yaml:"avro,omitempty" mapstructure:"avro"`
	Binary    *OmniFormatBinary          `yaml:"binary,omitempty" mapstructure:"binary"`
	CSV       *OmniFormatCSV             `yaml:"csv,omitempty" mapstructure:"csv"`
	Delimited *OmniFormatDelimited       `yaml:"delimited,omitempty" mapstructure:"delimited"`
	JSON      *OmniFormatJSON            `yaml:"json,omitempty" mapstructure:"json"`
	Custom    *OmniFormatCustom          `yaml:"custom,omitempty" mapstructure:"custom"`
	real      shared.SourceDataFormatter // internal used
}

func (of *OmniSourceDataFormat) getReal() shared.SourceDataFormatter {
	return of.real
}

// check verifies the fields and sets the default value if nessary.
// this function must be called after parsing.
func (of *OmniSourceDataFormat) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSourceDataFormat check failed") }()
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

func (of *OmniSourceDataFormat) setRealByAvro() (err error) {
	avro := of.Avro
	options := &shared.AvroFormatOpts{
		SourceColumnName:       avro.SourceColumnName,
		SchemaURL:              avro.SchemaURL,
		BytesToBase64:          avro.BytesToBase64,
		IgnoreDeserializeError: avro.IgnoreDeserializeError,
		SchemaPathOnGpdb:       avro.SchemaPathOnGpdb,
		SchemaCaOnGpdb:         avro.SchemaCaOnGpdb,
		SchemaCertOnGpdb:       avro.SchemaCertOnGpdb,
		SchemaKeyOnGpdb:        avro.SchemaKeyOnGpdb,
		SchemaMinTlsVersion:    avro.SchemaMinTlsVersion,
	}
	of.real, err = shared.NewAvroFormat(options)
	return
}

func (of *OmniSourceDataFormat) setRealByBinary() (err error) {
	of.real, err = shared.NewBinaryFormat(of.Binary.SourceColumnName)
	return
}

func (of *OmniSourceDataFormat) setRealByCSV() (err error) {
	columns := batchToSharedColumns(of.CSV.Columns)
	csv := of.CSV
	opts := &shared.CSVFormatOpts{
		Delimiter:         csv.Delimiter,
		Quote:             csv.Quote,
		Null:              csv.Null,
		Escape:            csv.Escape,
		ForceNotNull:      csv.ForceNotNull,
		NewLine:           csv.NewLine,
		FillMissingFields: csv.FillMissingFields,
		Header:            csv.Header,
	}
	of.real, err = shared.NewCSVFormat(columns, opts)
	return
}

func (of *OmniSourceDataFormat) setRealByDelimited() (err error) {
	columns := batchToSharedColumns(of.Delimited.Columns)
	delimiter := of.Delimited.Delimiter
	eol := of.Delimited.EolPrefix
	quote := of.Delimited.Quote
	escape := of.Delimited.Escape
	of.real, err = shared.NewDelimitedFormat(columns, delimiter, eol, quote, escape)
	return
}

func (of *OmniSourceDataFormat) setRealByJSON() (err error) {
	name, typ := of.JSON.getColumnFields()
	isJsonl := of.JSON.getIsJSONL()
	newLine := of.JSON.getNewLine()
	if isJsonl && newLine == "" {
		newLine = "\n"
	}
	of.real, err = shared.NewJSONFormat(name, typ, isJsonl, newLine)
	return
}

// custom params should be joined with ','
func (of *OmniSourceDataFormat) setRealByCustom() (err error) {
	custom := of.Custom
	columns := batchToSharedColumns(custom.Columns)
	udfName := custom.Name
	udfParam := strings.Join(custom.Options, ",")
	of.real, err = shared.NewCustomFormat(columns, udfName, udfParam)
	return
}

func (of *OmniSourceDataFormat) checkExactlyOne() error {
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

// OmniFormatAvro is corresponding to FormatAvro in proto
type OmniFormatAvro struct {
	SourceColumnName       string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
	SchemaURL              string `yaml:"schema_url,omitempty" mapstructure:"schema_url"`
	BytesToBase64          bool   `yaml:"bytes_to_base64,omitempty" mapstructure:"bytes_to_base64"`
	IgnoreDeserializeError bool   `yaml:"ignore_deserialize_error,omitempty" mapstructure:"ignore_deserialize_error"`
	SchemaPathOnGpdb       string `yaml:"schema_path_on_gpdb,omitempty" mapstructure:"schema_path_on_gpdb"`
	SchemaCaOnGpdb         string `yaml:"schema_ca_on_gpdb,omitempty" mapstructure:"schema_ca_on_gpdb"`
	SchemaCertOnGpdb       string `yaml:"schema_cert_on_gpdb,omitempty" mapstructure:"schema_cert_on_gpdb"`
	SchemaKeyOnGpdb        string `yaml:"schema_key_on_gpdb,omitempty" mapstructure:"schema_key_on_gpdb"`
	SchemaMinTlsVersion    string `yaml:"schema_min_tls_version,omitempty" mapstructure:"schema_min_tls_version"`
}

// OmniFormatBinary is corresponding to FormatBinary in proto
type OmniFormatBinary struct {
	SourceColumnName string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
}

// OmniFormatCSV is corresponding to FormatCSV in proto
type OmniFormatCSV struct {
	Columns           []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter         string                    `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
	Quote             string                    `yaml:"quote,omitempty" mapstructure:"quote"`
	Null              string                    `yaml:"null_string,omitempty" mapstructure:"null_string"`
	Escape            string                    `yaml:"escape,omitempty" mapstructure:"escape"`
	ForceNotNull      string                    `yaml:"force_not_null,omitempty" mapstructure:"force_not_null"`
	NewLine           string                    `yaml:"newline,omitempty" mapstructure:"newline"`
	FillMissingFields bool                      `yaml:"fill_missing_fields,omitempty" mapstructure:"fill_missing_fields"`
	Header            bool                      `yaml:"header,omitempty" mapstructure:"header"`
	Encoding          string                    `yaml:"encoding,omitempty" mapstructure:"encoding"`
}

// OmniFormatDelimited is corresponding to FormatDelimited in proto
type OmniFormatDelimited struct {
	Columns   []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter string                    `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
	EolPrefix string                    `yaml:"eol_prefix,omitempty" mapstructure:"eol_prefix"`
	Quote     string                    `yaml:"quote,omitempty" mapstructure:"quote"`
	Escape    string                    `yaml:"escape,omitempty" mapstructure:"escape"`
}

// OmniFormatJSON is corresponding to FormatJSON in proto
type OmniFormatJSON struct {
	Column  *OmniIntermediateColumn `yaml:"column,omitempty" mapstructure:"column"`
	IsJsonl bool                    `yaml:"is_jsonl,omitempty" mapstructure:"is_jsonl"`
	NewLine string                  `yaml:"newline,omitempty" mapstructure:"newline"`
}

func (j *OmniFormatJSON) getIsJSONL() bool {
	return j.IsJsonl
}

func (j *OmniFormatJSON) getNewLine() string {
	return j.NewLine
}

func (j *OmniFormatJSON) getColumnFields() (columnName string, columnType string) {
	column := j.Column
	if nil == column {
		return
	}
	return column.Name, column.Type
}

type OmniFormatCustom struct {
	Columns []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
	Name    string                    `yaml:"name,omitempty" mapstructure:"name"`
	Options []string                  `yaml:"options,omitempty" mapstructure:"options"`
}

// OmniIntermediateColumn is corresponding to IntermediateColumn in proto
type OmniIntermediateColumn struct {
	Name string `yaml:"name,omitempty" mapstructure:"name"`
	Type string `yaml:"type,omitempty" mapstructure:"type"`
}

func batchToSharedColumns(input []*OmniIntermediateColumn) []shared.Column {
	l := len(input)
	re := make([]shared.Column, l)
	for i, c := range input {
		re[i] = c.toColumn()
	}
	return re
}

func (of *OmniIntermediateColumn) toColumn() shared.Column {
	return shared.Column{
		Name: of.Name,
		Type: of.Type,
	}
}
