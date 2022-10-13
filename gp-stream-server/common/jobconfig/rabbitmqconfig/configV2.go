package rabbitmqconfig

import (
	"reflect"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
	"gopkg.in/yaml.v2"
)

type ConfigRabbitmqSource struct {
	Stream         string `yaml:"STREAM" default:""`
	Server         string `yaml:"SERVER"`
	Queue          string `yaml:"QUEUE" default:""`
	FallbackOffset string `yaml:"FALLBACK_OFFSET" default:""`
	VirtualHost    string `yaml:"VIRTUALHOST" default:"/"`
}

type ConfigRabbitmqCommit struct {
	MaxRow      int64  `yaml:"MAX_ROW"`
	Interval    int64  `yaml:"MINIMAL_INTERVAL"`
	Consistency string `yaml:"CONSISTENCY"`
}

type ConfigV2 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	Version  string  `yaml:"VERSION"`
	Rabbitmq struct {
		Input struct {
			Source      ConfigRabbitmqSource      `yaml:"SOURCE"`
			Transformer *shared.ConfigTransformer `yaml:"TRANSFORMER"`
			Data        *shared.ConfigInputOption `yaml:"DATA"`
			Meta        *shared.Meta              `yaml:"META"`
			Filter      string                    `yaml:"FILTER" default:"NULL"`
			Encoding    string                    `yaml:"ENCODING" default:"UTF8"`
			ErrorLimit  string                    `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output     shared.ConfigOutput    `yaml:"OUTPUT"`
		OutPuts    []*shared.ConfigOutput `yaml:"OUTPUTS" default:"EMPTY"`
		Commit     ConfigRabbitmqCommit   `yaml:"COMMIT"`
		Metadata   shared.ConfigMetadata  `yaml:"METADATA"`
		Properties map[string]string      `yaml:"PROPERTIES" default:"EMPTY"`
	} `yaml:"RABBITMQ"`
	Schedule shared.ConfigSchedule `yaml:"SCHEDULE"`
	Alert    shared.ConfigAlert    `yaml:"ALERT"`
}

func ParseConfigV2(data []byte) (*ConfigV2, error) {
	config := ConfigV2{}
	var err error
	if err = yaml.UnmarshalStrict([]byte(data), &config); err != nil {
		return nil, err
	}
	v := reflect.ValueOf(&config).Elem()
	err = shared.ValidateNode(v, reflect.StructField{})
	if err != nil {
		return nil, err
	}
	if config.Rabbitmq.Metadata.Schema == "$Output.Schema" {
		config.Rabbitmq.Metadata.Schema = config.Rabbitmq.Output.Schema
	}

	value := config.Rabbitmq.Input.Data
	if value != nil {
		if len(value.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for value is required in version 2")
		}
		value.Format = strings.ToUpper(value.Format)
	}
	meta := config.Rabbitmq.Input.Meta
	if nil != meta {
		err = meta.Verify()
	}
	return &config, err
}

func BuildConfigFromV2(v2 *ConfigV2) (cc *Config, err error) {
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

	c.Commit = v2.Rabbitmq.Commit
	c.Metadata = v2.Rabbitmq.Metadata
	if v2.Rabbitmq.Output.Table != "" {
		c.Output = &v2.Rabbitmq.Output
		if v2.Rabbitmq.OutPuts != nil {
			return nil, shared.ErrorBothOutputAndOutputs
		}
	} else {
		c.Outputs = v2.Rabbitmq.OutPuts
	}
	c.Source = v2.Rabbitmq.Input.Source
	c.Schedule = v2.Schedule
	c.Alert = v2.Alert

	input := &c.Input
	input.Encoding = v2.Rabbitmq.Input.Encoding
	input.ErrorLimit, err = shared.NewErrorLimit(v2.Rabbitmq.Input.ErrorLimit)
	if err != nil {
		return
	}
	input.Filter = v2.Rabbitmq.Input.Filter
	data := v2.Rabbitmq.Input.Data
	meta := v2.Rabbitmq.Input.Meta

	if data == nil {
		return nil, errors.Errorf("Must specify either Key or Value under Rabbitmq.INPUT")
	}

	input.Data, err = shared.NewSourceDataFormatterFromConfigInputOption(data)
	if err != nil {
		return
	}
	metaOption := (*shared.ConfigInputOption)(meta)

	input.Meta, err = shared.NewSourceDataFormatterFromConfigInputOption(metaOption)
	if err != nil {
		return
	}
	c.Properties = v2.Rabbitmq.Properties

	input.Transformer = v2.Rabbitmq.Input.Transformer
	cc = c
	return
}
