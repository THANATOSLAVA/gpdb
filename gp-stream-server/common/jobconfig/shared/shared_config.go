package shared

import "github.com/pkg/errors"

type GreenplumConnection struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Password string `yaml:"PASSWORD"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
}

type ConfigInput struct {
	Option        ConfigInputOption
	Filter        string `yaml:"FILTER" default:"NULL"`
	ErrorLimit    string `yaml:"ERROR_LIMIT"`
	LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
	LocalPort     int    `yaml:"LOCAL_PORT" default:"8080"`
}

// fields with default value can be not configured
type Column struct {
	Name string `yaml:"NAME"`
	Type string `yaml:"TYPE"`
}

type ConfigInputOption struct {
	Columns []Column `yaml:"COLUMNS" default:"EMPTY"`
	//Format is only used for V1
	Format          string `yaml:"FORMAT"`
	Location        int
	DelimitedOption struct {
		Delimiter string `yaml:"DELIMITER"`
	} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
	AvroOption struct {
		SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR"`
	} `yaml:"AVRO_OPTION" default:"EMPTY"`
	//KeyValueOption is used for V2
	KeyValueOption struct {
		KeyOption   *ConfigInputOption
		ValueOption *ConfigInputOption
	}
	CustomOption struct {
		Name     string `yaml:"NAME"`
		ParamStr string `yaml:"PARAMSTR"`
	} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
}

func (input *ConfigInput) Validate() error {
	for _, col := range input.Option.Columns {
		if col.Name == "" {
			return errors.Errorf("NAME is missing for Kafka.Input.Columns")
		}
		if col.Type == "" {
			return errors.Errorf("TYPE is missing for Kafka.Input.Columns %s", col.Name)
		}
	}
	if input.LocalPort <= 0 || input.LocalPort >= 65536 {
		return errors.Errorf("Invalid config parameter 'Kafka.Input.LocalPort'")
	}
	return nil
}

type ColumnMap struct {
	Name       string `yaml:"NAME"`
	Expression string `yaml:"EXPRESSION"`
}

type ConfigOutput struct {
	Table           string      `yaml:"TABLE"`
	Schema          string      `yaml:"SCHEMA" default:"public"`
	Mode            string      `yaml:"MODE" default:"insert"`
	MatchColumns    []string    `yaml:"MATCH_COLUMNS" default:"EMPTY"`
	UpdateColumns   []string    `yaml:"UPDATE_COLUMNS" default:"EMPTY"`
	UpdateCondition string      `yaml:"UPDATE_CONDITION" default:"NULL"`
	Mapping         []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
}

type ConfigMetadata struct {
	Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
}
