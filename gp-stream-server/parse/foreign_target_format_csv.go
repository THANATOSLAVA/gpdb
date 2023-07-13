package parse

// OmniForeignTargetFormatCSV is corresponding to FormatCSV in proto
type OmniForeignTargetFormatCSV struct {
	Columns    []*OmniForeignTargetCSVColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter  string                        `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
	Quote      string                        `yaml:"quote,omitempty" mapstructure:"quote"`
	Null       string                        `yaml:"null_string,omitempty" mapstructure:"null_string"`
	Escape     string                        `yaml:"escape,omitempty" mapstructure:"escape"`
	ForceQuote bool                          `yaml:"force_quote,omitempty" mapstructure:"force_quote"`
	NewLine    string                        `yaml:"newline,omitempty" mapstructure:"newline"`
	Header     bool                          `yaml:"header,omitempty" mapstructure:"header"`
	Encoding   string                        `yaml:"encoding,omitempty" mapstructure:"encoding"`
}

type OmniForeignTargetCSVColumn struct {
	Name   string `yaml:"name,omitempty" mapstructure:"name"`
	Header string `yaml:"header,omitempty" mapstructure:"header"`
}
