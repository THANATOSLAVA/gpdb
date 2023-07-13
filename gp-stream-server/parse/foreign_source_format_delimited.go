package parse

// OmniForeignSourceFormatDelimited is corresponding to FormatDelimited in proto
type OmniForeignSourceFormatDelimited struct {
	Columns   []*OmniForeignSourceColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter string                     `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
	EolPrefix string                     `yaml:"eol_prefix,omitempty" mapstructure:"eol_prefix"`
	Quote     string                     `yaml:"quote,omitempty" mapstructure:"quote"`
	Escape    string                     `yaml:"escape,omitempty" mapstructure:"escape"`
}
