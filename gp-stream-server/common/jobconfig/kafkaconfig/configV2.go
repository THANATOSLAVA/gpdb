package kafkaconfig

import (
	"reflect"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
	yaml "gopkg.in/yaml.v2"
)

type ConfigV2 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	Version  string  `yaml:"VERSION"`
	Kafka    struct {
		Input struct {
			Source struct {
				Brokers    string `yaml:"BROKERS"`
				Topic      string `yaml:"TOPIC"`
				Encryption bool   `yaml:"ENCRYPTION"`
			} `yaml:"SOURCE"`
			Key           *shared.ConfigInputOption `yaml:"KEY"`
			Value         *shared.ConfigInputOption `yaml:"VALUE"`
			Filter        string                    `yaml:"FILTER" default:"NULL"`
			ErrorLimit    string                    `yaml:"ERROR_LIMIT"`
			LocalHostname string                    `yaml:"LOCAL_HOSTNAME" default:"$hostname"`
			LocalPort     int                       `yaml:"LOCAL_PORT" default:"8080"`
		} `yaml:"INPUT"`
		Output     shared.ConfigOutput   `yaml:"OUTPUT"`
		Commit     ConfigKafkaCommit     `yaml:"COMMIT"`
		Metadata   shared.ConfigMetadata `yaml:"METADATA"`
		Poll       ConfigPoll            `yaml:"POLL"`
		Task       ConfigTask            `yaml:"TASK"`
		Properties map[string]string     `yaml:"PROPERTIES" default:"EMPTY"`
	} `yaml:"KAFKA"`
}

func ParseConfigV2(data []byte) (*ConfigV2, error) {
	config := ConfigV2{}
	if err := yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		return nil, err
	}
	v := reflect.ValueOf(&config).Elem()
	err := shared.ValidateNode(v, reflect.StructField{})
	if err != nil {
		return nil, err
	}
	if config.Kafka.Metadata.Schema == "$Output.Schema" {
		config.Kafka.Metadata.Schema = config.Kafka.Output.Schema
	}

	key := config.Kafka.Input.Key
	if key != nil {
		if len(key.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for key is required in version 2")
		}
		key.Format = strings.ToUpper(key.Format)
	}

	value := config.Kafka.Input.Value
	if value != nil {
		if len(value.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for value is required in version 2")
		}
		value.Format = strings.ToUpper(value.Format)
	}

	return &config, nil
}

func BuildConfigFromV2(v2 *ConfigV2) (*Config, error) {
	c := &Config{}
	c.DBConnection.Database = v2.Database
	c.DBConnection.Host = v2.Host
	c.DBConnection.Port = v2.Port
	c.DBConnection.User = v2.User
	if v2.Password == nil {
		c.DBConnection.Password = ""
	} else {
		c.DBConnection.Password = *v2.Password
	}

	c.Kafka.Commit = v2.Kafka.Commit
	c.Kafka.Metadata = v2.Kafka.Metadata
	c.Kafka.Output = v2.Kafka.Output
	c.Kafka.Poll = v2.Kafka.Poll
	c.Kafka.Task = v2.Kafka.Task
	c.Kafka.Properties = v2.Kafka.Properties
	c.Kafka.Source = v2.Kafka.Input.Source

	input := &c.Kafka.Input
	input.LocalHostname = v2.Kafka.Input.LocalHostname
	input.LocalPort = v2.Kafka.Input.LocalPort
	input.ErrorLimit = v2.Kafka.Input.ErrorLimit
	input.Filter = v2.Kafka.Input.Filter

	key := v2.Kafka.Input.Key
	value := v2.Kafka.Input.Value

	if key != nil && value != nil {
		if key.Format == "CSV" || value.Format == "CSV" {
			return nil, errors.Errorf("CSV is not supported when key and value are both speicified")
		}
		key.Location = DataLocationKey
		value.Location = DataLocationValue

		input.Option.Columns = append(key.Columns, value.Columns...)
		input.Option.Format = "KEYVALUE"

		input.Option.KeyValueOption.KeyOption = key
		input.Option.KeyValueOption.ValueOption = value
		input.Option.Location = DataLocationKeyValue
		return c, nil
	}

	if key != nil {
		key.Location = DataLocationKey
		input.Option = *key
		return c, nil
	}

	if value != nil {
		value.Location = DataLocationValue
		input.Option = *value
		return c, nil
	}

	return nil, errors.Errorf("Must specify either Key or Value under KAFKA.INPUT")
}
