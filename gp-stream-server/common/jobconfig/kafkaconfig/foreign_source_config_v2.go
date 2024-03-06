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
			Source      ConfigKafkaSource               `yaml:"SOURCE"`
			Transformer *shared.ConfigTransformer       `yaml:"TRANSFORMER"`
			Key         *shared.ConfigInputOption       `yaml:"KEY"`
			Value       *shared.ConfigInputOption       `yaml:"VALUE"`
			Meta        *shared.Meta                    `yaml:"META"`
			Header      *shared.ConfigHeaderInputOption `yaml:"HEADER"`
			Filter      string                          `yaml:"FILTER" default:"NULL"`
			Encoding    string                          `yaml:"ENCODING" default:"UTF8"`
			ErrorLimit  string                          `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output     shared.ConfigGreenplumOutput    `yaml:"OUTPUT"`
		OutPuts    []*shared.ConfigGreenplumOutput `yaml:"OUTPUTS" default:"EMPTY"`
		Commit     ConfigKafkaCommit               `yaml:"COMMIT"`
		Metadata   shared.ConfigMetadata           `yaml:"METADATA"`
		Poll       ConfigPoll                      `yaml:"POLL"`
		Task       ConfigTask                      `yaml:"TASK"`
		Properties map[string]string               `yaml:"PROPERTIES" default:"EMPTY"`
	} `yaml:"KAFKA"`
	Schedule shared.ConfigSchedule `yaml:"SCHEDULE"`
	Alert    shared.ConfigAlert    `yaml:"ALERT"`
}

// errors
var (
	errorBothOutputAndOutputs = errors.New("only one of OUTPUT and OUTPUTS can be configured")
)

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
	meta := config.Kafka.Input.Meta
	if nil != meta {
		err = meta.Verify()
	}
	header := config.Kafka.Input.Header
	if header != nil {
		if len(header.Columns) == 0 {
			return nil, errors.Errorf("Columns definition for header is required in version 2")
		}
		header.Format = strings.ToUpper(header.Format)
	}
	return &config, err
}

func BuildConfigFromV2(v2 *ConfigV2) (cc *ForeignSourceJobConfig, err error) {
	c := &ForeignSourceJobConfig{}
	c.DBConnection.Database = v2.Database
	c.DBConnection.Host = v2.Host
	c.DBConnection.Port = v2.Port
	c.DBConnection.User = v2.User
	if v2.Password == nil {
		c.DBConnection.Password = ""
	} else {
		c.DBConnection.Password = *v2.Password
	}

	c.Commit = v2.Kafka.Commit
	c.Metadata = v2.Kafka.Metadata
	if v2.Kafka.Output.Table != "" {
		c.Output = &v2.Kafka.Output
		if v2.Kafka.OutPuts != nil {
			return nil, errorBothOutputAndOutputs
		}
	} else {
		c.Outputs = v2.Kafka.OutPuts
	}
	c.Poll = v2.Kafka.Poll
	c.Task = v2.Kafka.Task
	c.Properties = v2.Kafka.Properties
	c.Source = v2.Kafka.Input.Source
	c.Schedule = v2.Schedule
	c.Alert = v2.Alert

	input := &c.Input
	input.Encoding = v2.Kafka.Input.Encoding
	input.ErrorLimit, err = shared.NewErrorLimit(v2.Kafka.Input.ErrorLimit)
	if err != nil {
		return
	}
	input.Filter = v2.Kafka.Input.Filter

	var (
		key    = v2.Kafka.Input.Key
		value  = v2.Kafka.Input.Value
		meta   = v2.Kafka.Input.Meta
		header = v2.Kafka.Input.Header
	)

	if key == nil && value == nil {
		return nil, errors.Errorf("Must specify either Key or Value under KAFKA.INPUT")
	}
	if key != nil && value != nil {
		if key.Format == "CSV" || value.Format == "CSV" {
			return nil, errors.Errorf("CSV is not supported when key and value are both speicified")
		}
	}

	if input.Key, err = shared.NewSourceDataFormatterFromConfigInputOption(key); err != nil {
		return
	}
	if input.Value, err = shared.NewSourceDataFormatterFromConfigInputOption(value); err != nil {
		return
	}
	if input.Meta, err = shared.NewSourceDataFormatterFromConfigInputOption((*shared.ConfigInputOption)(meta)); err != nil {
		return
	}
	if header != nil {
		if input.Header, err = shared.NewSourceDataFormatterFromConfigInputOption(&header.ConfigInputOption); err != nil {
			return
		}
		input.BinaryHeaders = header.BinaryHeaders
	}

	input.Transformer = v2.Kafka.Input.Transformer
	cc = c
	return
}
