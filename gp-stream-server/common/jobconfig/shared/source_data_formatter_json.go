package shared

import "strings"

var _ SourceDataFormatter = (*JSONSourceDataFormat)(nil)

// JSONSourceDataFormat is a JSON format
type JSONSourceDataFormat struct {
	Column  Column
	columns []Column
	IsJsonl bool
	NewLine string
}

// GetColumns returns Columns list
func (format *JSONSourceDataFormat) GetColumns() []Column {
	return format.columns
}

// NewJSONSourceDataFormat returns a new JSON format
func NewJSONSourceDataFormat(columnName, columnType string, isJsonl bool, newLine string) (jf *JSONSourceDataFormat, err error) {
	if columnType == "" {
		columnType = TypeJSON
	} else {
		/*
		 * Support JSON,JSONB,GP_JSONB, GP_JSON types.
		 * JSON and JSONB are greenplum internal types.
		 * GP_JSON and GP_JSONB are created by dataflow
		 * extension. They will keep the ill-formed unicode
		 * encoding sequences in the json object instead
		 * of reporting error directly, this is good for
		 * stream loading.
		 */
		columnType = strings.ToUpper(columnType)
		switch columnType {
		case TypeJSON:
		case TypeJSONB:
		case TypeGP_JSONB:
		case TypeGP_JSON:
		default:
			return nil, ErrInvalidTypeForJSON
		}
	}
	return &JSONSourceDataFormat{
		Column: Column{
			Name: columnName,
			Type: columnType,
		},
		columns: newSingleColumns(columnName, columnType),
		IsJsonl: isJsonl,
		NewLine: newLine,
	}, nil
}
