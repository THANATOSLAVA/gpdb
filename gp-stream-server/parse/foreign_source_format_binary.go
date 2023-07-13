package parse

// OmniForeignSourceFormatBinary is corresponding to FormatBinary in proto
type OmniForeignSourceFormatBinary struct {
	SourceColumnName string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
}
