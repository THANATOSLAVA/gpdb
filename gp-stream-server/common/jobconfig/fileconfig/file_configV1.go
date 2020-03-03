package fileconfig

import (
	"reflect"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"gopkg.in/yaml.v2"
)

type ConfigV1 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	File     struct {
		Input struct {
			Source struct {
				Url string `yaml:"URL"`
			} `yaml:"SOURCE"`
			Columns         []shared.Column `yaml:"COLUMNS" default:"EMPTY"`
			Format          string          `yaml:"FORMAT"`
			Meta            *shared.Meta    `yaml:"META"`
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
			Filter     string `yaml:"FILTER" default:"NULL"`
			ErrorLimit string `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output   shared.ConfigOutput   `yaml:"OUTPUT"`
		Metadata shared.ConfigMetadata `yaml:"METADATA"`
	} `yaml:"FILE"`
	Schedule shared.ConfigSchedule `yaml:"SCHEDULE"`
}

func ParseFileConfigV1(data []byte) (*ConfigV1, error) {
	config := ConfigV1{}
	var err error
	if err = yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		return nil, err
	}
	v := reflect.ValueOf(&config).Elem()
	err = shared.ValidateNode(v, reflect.StructField{})
	if err != nil {
		return nil, err
	}
	if config.File.Metadata.Schema == "$Output.Schema" {
		config.File.Metadata.Schema = config.File.Output.Schema
	}
	config.File.Input.Format = strings.ToUpper(config.File.Input.Format)
	meta := config.File.Input.Meta
	if nil != meta {
		err = meta.Verify()
	}
	return &config, err
}

func BuildConfigFromV1(v1 *ConfigV1) *Config {
	c := &Config{}
	c.DBConnection.Database = v1.Database
	c.DBConnection.Host = v1.Host
	c.DBConnection.Port = v1.Port
	c.DBConnection.User = v1.User
	if v1.Password == nil {
		c.DBConnection.Password = ""
	} else {
		c.DBConnection.Password = *v1.Password
	}

	c.Source = v1.File.Input.Source
	c.Metadata = v1.File.Metadata
	c.Output = v1.File.Output
	c.Schedule = v1.Schedule

	input := &c.Input

	input.ErrorLimit = v1.File.Input.ErrorLimit
	input.Filter = v1.File.Input.Filter

	if meta := v1.File.Input.Meta; nil != meta {
		input.Option.Meta = *meta
	}

	input.Option.Columns = v1.File.Input.Columns
	input.Option.Format = v1.File.Input.Format
	input.Option.AvroOption = v1.File.Input.AvroOption
	input.Option.DelimitedOption = v1.File.Input.DelimitedOption
	input.Option.CustomOption = v1.File.Input.CustomOption
	return c
}
