package kafkaconfig

import (
	"reflect"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	yaml "gopkg.in/yaml.v2"
)

const (
	warningConfigV1Deprecated = "**** configuration V1 will be deprecated! Please use the latest version ****"
)

type ConfigV1 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	Kafka    struct {
		Input struct {
			Source          ConfigKafkaSource `yaml:"SOURCE"`
			Columns         []shared.Column   `yaml:"COLUMNS" default:"EMPTY"`
			Format          string            `yaml:"FORMAT"`
			DelimitedOption struct {
				Delimiter string `yaml:"DELIMITER,omitempty"`
				EolPrefix string `yaml:"EOL_PREFIX,omitempty"`
				Quote     string `yaml:"QUOTE,omitempty"`
				Escape    string `yaml:"ESCAPE,omitempty"`
			} `yaml:"DELIMITED_OPTION,omitempty" default:"EMPTY"`
			AvroOption struct {
				SchemaURL string `yaml:"SCHEMA_REGISTRY_ADDR,omitempty"`
			} `yaml:"AVRO_OPTION,omitempty" default:"EMPTY"`
			CustomOption struct {
				Name     string `yaml:"NAME,omitempty"`
				ParamStr string `yaml:"PARAMSTR,omitempty"`
			} `yaml:"CUSTOM_OPTION,omitempty" default:"EMPTY"`
			Filter     string `yaml:"FILTER,omitempty" default:"NULL"`
			Encoding   string `yaml:"ENCODING,omitempty" default:"UTF8"`
			ErrorLimit string `yaml:"ERROR_LIMIT,omitempty"`
		} `yaml:"INPUT,omitempty"`
		Output     shared.ConfigGreenplumOutput `yaml:"OUTPUT"`
		Commit     ConfigKafkaCommit            `yaml:"COMMIT"`
		Metadata   shared.ConfigMetadata        `yaml:"METADATA"`
		Poll       ConfigPoll                   `yaml:"POLL"`
		Task       ConfigTask                   `yaml:"TASK"`
		Properties map[string]string            `yaml:"PROPERTIES" default:"EMPTY"`
	} `yaml:"KAFKA"`
}

func ParseConfigV1(data []byte) (*ConfigV1, error) {
	if gpss.Glogger != nil {
		gpss.Glogger.Warningln(warningConfigV1Deprecated)
	}
	config := ConfigV1{}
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
	config.Kafka.Input.Format = strings.ToUpper(config.Kafka.Input.Format)
	return &config, nil
}

func BuildConfigFromV1(v1 *ConfigV1) (cc *ForeignSourceJobConfig, err error) {
	c := &ForeignSourceJobConfig{}
	c.DBConnection.Database = v1.Database
	c.DBConnection.Host = v1.Host
	c.DBConnection.Port = v1.Port
	c.DBConnection.User = v1.User
	if v1.Password == nil {
		c.DBConnection.Password = ""
	} else {
		c.DBConnection.Password = *v1.Password
	}

	c.Source = v1.Kafka.Input.Source
	c.Commit = v1.Kafka.Commit
	c.Metadata = v1.Kafka.Metadata
	c.Output = &v1.Kafka.Output
	c.Poll = v1.Kafka.Poll
	c.Task = v1.Kafka.Task
	c.Properties = v1.Kafka.Properties

	input := &c.Input

	input.Encoding = v1.Kafka.Input.Encoding
	input.ErrorLimit, err = shared.NewErrorLimit(v1.Kafka.Input.ErrorLimit)
	if err != nil {
		return
	}
	input.Filter = v1.Kafka.Input.Filter

	// Why need this?
	// ForeignSourceJobConfig v2 requires the value content is not empty, but v1 does not.
	// Column definition cloud be empty is v1, and there will be a nil column after parsing.
	// An nil Columns is equal to an empty Columns which is not a nil Columns but is empty in our server.
	// But when we convert/parse to v3 style file, it massters.
	// So use a empty Columns instead of a nil Columns here for converting and testing more easily.
	// The code can be removed when we parse v1 using viper.
	var columns = make([]shared.Column, 0)
	if len(v1.Kafka.Input.Columns) != 0 {
		columns = v1.Kafka.Input.Columns
	}
	option := &shared.ConfigInputOption{
		Columns:         columns,
		Format:          v1.Kafka.Input.Format,
		DelimitedOption: v1.Kafka.Input.DelimitedOption,
		CustomOption:    v1.Kafka.Input.CustomOption,
	}
	option.AvroOption.SchemaURL = v1.Kafka.Input.AvroOption.SchemaURL
	option.AvroOption.BytesToBase64 = false
	option.AvroOption.ShadowPasswd = false

	input.Value, err = shared.NewSourceDataFormatterFromConfigInputOption(option)
	if err != nil {
		return
	}
	cc = c
	return
}
