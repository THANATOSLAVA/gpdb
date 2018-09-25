package common

import (
	"reflect"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

type ConfigV2 struct {
	Database string `yaml:"DATABASE"`
	User     string `yaml:"USER"`
	Host     string `yaml:"HOST"`
	Port     int    `yaml:"PORT"`
	Version  string `yaml:"VERSION"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers string `yaml:"BROKERS"`
				Topic   string `yaml:"TOPIC"`
			} `yaml:"SOURCE"`
			Key           *FormatOption `yaml:"KEY"`
			Value         *FormatOption `yaml:"VALUE"`
			ErrorLimit    string        `yaml:"ERROR_LIMIT"`
			LocalHostname string        `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     string        `yaml:"LOCAL_PORT" default:"8080"`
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

func ParseConfigV2(data []byte) *ConfigV2 {
	config := ConfigV2{}
	if err := yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		gplog.Fatal(errors.Errorf("Failed to parse config file: %v", err), "")
	}
	v := reflect.ValueOf(&config).Elem()
	validateNode(v, reflect.StructField{})
	if config.Kafka.Metadata.Schema == "$Output.Schema" {
		config.Kafka.Metadata.Schema = config.Kafka.Output.Schema
	}

	key := config.Kafka.Input.Key
	if key != nil {
		if len(key.Columns) == 0 {
			gplog.Fatal(errors.Errorf("Columns definition for key is required in version 2"), "")
		}
		key.Format = strings.ToUpper(key.Format)
	}

	value := config.Kafka.Input.Value
	if value != nil {
		if len(value.Columns) == 0 {
			gplog.Fatal(errors.Errorf("Columns definition for value is required in version 2"), "")
		}
		value.Format = strings.ToUpper(value.Format)
	}

	return &config
}

func BuildConfigFromV2(v2 *ConfigV2) *Config {
	c := &Config{}
	c.Database = v2.Database
	c.Debug = v2.Debug
	c.Host = v2.Host
	c.Port = v2.Port
	c.User = v2.User

	c.Kafka.Commit = v2.Kafka.Commit
	c.Kafka.Metadata = v2.Kafka.Metadata
	c.Kafka.Output = v2.Kafka.Output

	input := &c.Kafka.Input
	input.Source = v2.Kafka.Input.Source
	input.LocalHostname = v2.Kafka.Input.LocalHostname
	input.LocalPort = v2.Kafka.Input.LocalPort
	input.ErrorLimit = v2.Kafka.Input.ErrorLimit

	key := v2.Kafka.Input.Key
	value := v2.Kafka.Input.Value

	if key != nil && value != nil {
		if key.Format == "CSV" || value.Format == "CSV" {
			gplog.Fatal(errors.Errorf("CSV is not supported when key and value are both speicified"), "")
		}
		key.Location = DataLocationKey
		value.Location = DataLocationValue

		input.Option.Columns = append(key.Columns, value.Columns...)
		input.Option.Format = "KEYVALUE"

		input.Option.KeyValueOption.KeyOption = key
		input.Option.KeyValueOption.ValueOption = value
		input.Option.Location = DataLocationKeyValue
		return c
	}

	if key != nil {
		key.Location = DataLocationKey
		input.Option = *key
		return c
	}

	if value != nil {
		value.Location = DataLocationValue
		input.Option = *value
		return c
	}

	gplog.Fatal(errors.Errorf("Must specify either Key or Value under KAFKA.INPUT"), "")
	return c
}
