package shared

var _ TargetDataFormatter = (*JSONTargetDataFormat)(nil)

// JSONTargetDataFormat is a JSON format
type JSONTargetDataFormat struct {
	Columns     []Column
	IsJsonLines bool
	NewLine     string
}

// GetColumns returns Columns list
func (format *JSONTargetDataFormat) GetColumns() []Column {
	return format.Columns
}

// NewJSONTargetDataFormat returns a new JSON format
func NewJSONTargetDataFormat(columns []Column, isJsonLines bool, newLine string) (jf *JSONTargetDataFormat, err error) {
	return &JSONTargetDataFormat{Columns: columns, IsJsonLines: isJsonLines, NewLine: newLine}, nil
}
