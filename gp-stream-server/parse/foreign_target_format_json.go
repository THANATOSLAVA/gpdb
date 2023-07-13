package parse

// OmniForeignTargetFormatJSON is corresponding to FormatJSON in proto
type OmniForeignTargetFormatJSON struct {
	Columns     []*OmniForeignTargetJsonColumn `yaml:"columns" mapstructure:"columns"`
	IsJsonLines bool                           `yaml:"is_jsonl,omitempty" mapstructure:"is_jsonl"`
	NewLine     string                         `yaml:"newline,omitempty" mapstructure:"newline"`
}

func (format *OmniForeignTargetFormatJSON) GetIsJsonLines() bool {
	return format.IsJsonLines
}

func (format *OmniForeignTargetFormatJSON) GetNewLine() string {
	return format.NewLine
}

type OmniForeignTargetJsonColumn struct {
	Name string `yaml:"name,omitempty" mapstructure:"name"`
	Key  string `yaml:"key,omitempty" mapstructure:"key"`
}
