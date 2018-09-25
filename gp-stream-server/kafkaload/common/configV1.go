package common

import (
	"reflect"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

type ConfigV1 struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers string `yaml:"BROKERS"`
				Topic   string `yaml:"TOPIC"`
			} `yaml:"SOURCE"`
			Columns         []Column `yaml:"COLUMNS" default:"EMPTY"`
			Format          string   `yaml:"FORMAT"`
			DelimitedOption struct {
				Delimiter string `yaml:"DELIMITER"`
			} `yaml:"DELIMITED_OPTION" default:"EMPTY"`
			AvroOption struct {
				SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR"`
			} `yaml:"AVRO_OPTION" default:"EMPTY"`
			CustomOption struct {
				Name     string `yaml:"NAME"`
				ParamStr string `yaml:"PARAMSTR"`
			} `yaml:"CUSTOM_OPTION" default:"EMPTY"`
			ErrorLimit    string `yaml:"ERROR_LIMIT"`
			LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     string `yaml:"LOCAL_PORT" default:"8080"`
		} `yaml:"INPUT"`
		Output struct {
			Table   string      `yaml:"TABLE"`
			Schema  string      `yaml:"SCHEMA" default:"public"`
			Mapping []ColumnMap `yaml:"MAPPING" default:"EMPTY"`
		} `yaml:"OUTPUT"`
		Commit struct {
			MaxRow   string `yaml:"MAX_ROW" default:"0"`
			Interval string `yaml:"MINIMAL_INTERVAL" default:"0"`
		} `yaml:"COMMIT"`
		Metadata struct {
			Schema string `yaml:"SCHEMA" default:"$Output.Schema"`
		} `yaml:"METADATA"`
	} `yaml:"KAFKA"`
	Debug struct {
		Granularity string `yaml:"GRANULARITY" default:"200"`
	} `yaml:"DEBUG"`
}

func ParseConfigV1(data []byte) *ConfigV1 {
	config := ConfigV1{}
	if err := yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		gplog.Fatal(errors.Errorf("Failed to parse config file: %v", err), "")
	}
	v := reflect.ValueOf(&config).Elem()
	validateNode(v, reflect.StructField{})
	if config.Kafka.Metadata.Schema == "$Output.Schema" {
		config.Kafka.Metadata.Schema = config.Kafka.Output.Schema
	}
	config.Kafka.Input.Format = strings.ToUpper(config.Kafka.Input.Format)
	return &config
}

func BuildConfigFromV1(v1 *ConfigV1) *Config {
	c := &Config{}
	c.Database = v1.Database
	c.Debug = v1.Debug
	c.Host = v1.Host
	c.Port = v1.Port
	c.User = v1.User

	c.Kafka.Commit = v1.Kafka.Commit
	c.Kafka.Metadata = v1.Kafka.Metadata
	c.Kafka.Output = v1.Kafka.Output

	input := &c.Kafka.Input
	input.Source = v1.Kafka.Input.Source
	input.LocalHostname = v1.Kafka.Input.LocalHostname
	input.LocalPort = v1.Kafka.Input.LocalPort
	input.ErrorLimit = v1.Kafka.Input.ErrorLimit

	input.Option.Columns = v1.Kafka.Input.Columns
	input.Option.Format = v1.Kafka.Input.Format
	input.Option.AvroOption = v1.Kafka.Input.AvroOption
	input.Option.DelimitedOption = v1.Kafka.Input.DelimitedOption
	input.Option.CustomOption = v1.Kafka.Input.CustomOption
	input.Option.Location = DataLocationValue
	return c
}
