package parse

type OmniForeignSourceFormatCustom struct {
	Columns []*OmniForeignSourceColumn `yaml:"columns" mapstructure:"columns"`
	Name    string                     `yaml:"name,omitempty" mapstructure:"name"`
	Options []string                   `yaml:"options,omitempty" mapstructure:"options"`
}
