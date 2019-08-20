package kafkaconfig

import (
	"reflect"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

type ConfigV1 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers    string `yaml:"BROKERS"`
				Topic      string `yaml:"TOPIC"`
				Encryption bool   `yaml:"ENCRYPTION"`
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
			Filter        string `yaml:"FILTER" default:"NULL"`
			ErrorLimit    string `yaml:"ERROR_LIMIT"`
			LocalHostname string `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     string `yaml:"LOCAL_PORT" default:"8080"`
		} `yaml:"INPUT"`
		Output     ConfigKafkaOutput   `yaml:"OUTPUT"`
		Commit     ConfigKafkaCommit   `yaml:"COMMIT"`
		Metadata   ConfigKafkaMetadata `yaml:"METADATA"`
		Poll       ConfigPoll          `yaml:"POLL"`
		Task       ConfigTask          `yaml:"TASK"`
		Properties map[string]string   `yaml:"PROPERTIES" default:"EMPTY"`
	} `yaml:"KAFKA"`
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
	c.Host = v1.Host
	c.Port = v1.Port
	c.User = v1.User
	if v1.Password == nil {
		c.Password = ""
	} else {
		c.Password = *v1.Password
	}

	c.Kafka.Commit = v1.Kafka.Commit
	c.Kafka.Metadata = v1.Kafka.Metadata
	c.Kafka.Output = v1.Kafka.Output
	c.Kafka.Poll = v1.Kafka.Poll
	c.Kafka.Task = v1.Kafka.Task
	c.Kafka.Properties = v1.Kafka.Properties

	input := &c.Kafka.Input
	input.Source = v1.Kafka.Input.Source
	input.LocalHostname = v1.Kafka.Input.LocalHostname
	input.LocalPort = v1.Kafka.Input.LocalPort
	input.ErrorLimit = v1.Kafka.Input.ErrorLimit
	input.Filter = v1.Kafka.Input.Filter

	input.Option.Columns = v1.Kafka.Input.Columns
	input.Option.Format = v1.Kafka.Input.Format
	input.Option.AvroOption = v1.Kafka.Input.AvroOption
	input.Option.DelimitedOption = v1.Kafka.Input.DelimitedOption
	input.Option.CustomOption = v1.Kafka.Input.CustomOption
	input.Option.Location = DataLocationValue
	return c
}
