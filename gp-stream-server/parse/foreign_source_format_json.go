package parse

// OmniForeignSourceFormatJSON is corresponding to FormatJSON in proto
type OmniForeignSourceFormatJSON struct {
	Column      *OmniForeignSourceColumn `yaml:"column,omitempty" mapstructure:"column"`
	IsJsonLines bool                     `yaml:"is_jsonl,omitempty" mapstructure:"is_jsonl"`
	NewLine     string                   `yaml:"newline,omitempty" mapstructure:"newline"`
}

func (j *OmniForeignSourceFormatJSON) getIsJsonLines() bool {
	return j.IsJsonLines
}

func (j *OmniForeignSourceFormatJSON) getNewLine() string {
	return j.NewLine
}

func (j *OmniForeignSourceFormatJSON) getColumnFields() (columnName string, columnType string) {
	column := j.Column
	if nil == column {
		return
	}
	return column.Name, column.Type
}
