package shared

import "github.com/pkg/errors"

// SourceDataFormatter is one of the valid formats.
// Each implementation of SourceDataFormatter will have its own sets of
// extra options, used by corresponding Format in server/format package.
type SourceDataFormatter interface {
	GetColumns() []Column // Used by exec engine to create external table
}

func newSingleColumns(name string, typ string) []Column {
	if "" == name {
		return nil
	}
	return []Column{{Name: name, Type: typ}}
}

// NewSourceDataFormatterFromConfigInputOption converts ConfigInputOption to one of SourceDataFormatter
// ConfigInputOption is the same layout of yaml config. Options of every type of format exists at the
// same level. By converting to a SourceDataFormatter we eliminate this complexity.
func NewSourceDataFormatterFromConfigInputOption(option *ConfigInputOption) (format SourceDataFormatter, err error) {
	if option == nil {
		return
	}
	// If no column name in ConfigInputOption, provide a default for single column types.
	// Currently, AVRO, BINARY and JSON are single column types.
	firstColumnName := ""
	firstColumnType := ""
	if len(option.Columns) > 0 {
		// Use the first column if provided in ConfigInputOption
		firstColumnName = option.Columns[0].Name
		firstColumnType = option.Columns[0].Type
	}
	switch option.Format {
	case "DELIMITED":
		format, err = NewDelimitedSourceDataFormat(option.Columns, option.DelimitedOption.Delimiter, option.DelimitedOption.EolPrefix, option.DelimitedOption.Quote, option.DelimitedOption.Escape)
	case "CSV":
		format, err = NewCSVSourceDataFormat(option.Columns, &CSVSourceDataFormatOpts{
			Delimiter:         option.CSVOption.Delimiter,
			Quote:             option.CSVOption.Quote,
			Null:              option.CSVOption.Null,
			Escape:            option.CSVOption.Escape,
			ForceNotNull:      option.CSVOption.ForceNotNull,
			NewLine:           option.CSVOption.NewLine,
			FillMissingFields: option.CSVOption.FillMissingFields,
			Header:            option.CSVOption.Header,
			FormatJob:         option.CSVOption.FormatJob,
		})
	case "AVRO":
		format, err = NewAvroSourceDataFormat(&AvroSourceDataFormatOpts{
			SourceColumnName:       firstColumnName,
			SchemaURL:              option.AvroOption.SchemaURL,
			SchemaPathOnGpdb:       option.AvroOption.SchemaPathOnGpdb,
			SchemaCaOnGpdb:         option.AvroOption.SchemaCaOnGpdb,
			SchemaCertOnGpdb:       option.AvroOption.SchemaCertOnGpdb,
			SchemaKeyOnGpdb:        option.AvroOption.SchemaKeyOnGpdb,
			SchemaMinTlsVersion:    option.AvroOption.SchemaMinTlsVersion,
			ShadowPasswd:           option.AvroOption.ShadowPasswd,
			BytesToBase64:          option.AvroOption.BytesToBase64,
			IgnoreDeserializeError: option.AvroOption.IgnoreDeserializeError})
	case "JSON":
		format, err = NewJSONSourceDataFormat(firstColumnName, firstColumnType, false, "")
	case "JSONL":
		newLine := option.JSONLOption.NewLine
		if newLine == "" {
			newLine = "\n"
		}
		format, err = NewJSONSourceDataFormat(firstColumnName, firstColumnType, true, newLine)
	case "BINARY":
		format, err = NewBinarySourceDataFormat(firstColumnName)
	case "PROTOBUF":
		format, err = NewProtobufSourceDataFormat(option.Columns)
	case "CUSTOM":
		format, err = NewCustomSourceDataFormat(option.Columns, option.CustomOption.Name, option.CustomOption.ParamStr)
	default:
		err = errors.Errorf("%s formatter is not supported!", option.Format)
	}
	if err == nil {
		columns := format.GetColumns()
		// Both column names and type are required, check if any missing
		for _, col := range columns {
			if col.Name == "" {
				err = errors.Errorf("NAME is missing for Input.Columns")
				break
			}
			if col.Type == "" {
				err = errors.Errorf("TYPE is missing for Input.Columns %s", col.Name)
				break
			}
		}
	}
	return
}
