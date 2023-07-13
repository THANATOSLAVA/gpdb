package parse

// OmniForeignSourceFormatCSV is corresponding to FormatCSV in proto
type OmniForeignSourceFormatCSV struct {
	Columns           []*OmniForeignSourceColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter         string                     `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
	Quote             string                     `yaml:"quote,omitempty" mapstructure:"quote"`
	Null              string                     `yaml:"null_string,omitempty" mapstructure:"null_string"`
	Escape            string                     `yaml:"escape,omitempty" mapstructure:"escape"`
	ForceNotNull      string                     `yaml:"force_not_null,omitempty" mapstructure:"force_not_null"`
	NewLine           string                     `yaml:"newline,omitempty" mapstructure:"newline"`
	FillMissingFields bool                       `yaml:"fill_missing_fields,omitempty" mapstructure:"fill_missing_fields"`
	Header            bool                       `yaml:"header,omitempty" mapstructure:"header"`
	Encoding          string                     `yaml:"encoding,omitempty" mapstructure:"encoding"`
}
