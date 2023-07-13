package fileconfig

import (
	"errors"
	"reflect"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"gopkg.in/yaml.v2"
)

// ForeignSourceJobConfigV2 represents the yaml config structure
type ForeignSourceJobConfigV2 struct {
	Database string  `yaml:"DATABASE"`
	User     string  `yaml:"USER"`
	Password *string `yaml:"PASSWORD"`
	Host     string  `yaml:"HOST"`
	Port     int     `yaml:"PORT"`
	Version  string  `yaml:"VERSION"`
	File     struct {
		Input struct {
			Source struct {
				URL  string     `yaml:"URL" default:"NULL"`
				EXEC ConfigExec `yaml:"EXEC"`
			} `yaml:"SOURCE"`
			Value      *shared.ConfigInputOption `yaml:"VALUE"`
			Meta       *shared.Meta              `yaml:"META"`
			Filter     string                    `yaml:"FILTER" default:"NULL"`
			Encoding   string                    `yaml:"ENCODING" default:"UTF8"`
			ErrorLimit string                    `yaml:"ERROR_LIMIT"`
		} `yaml:"INPUT"`
		Output   shared.ConfigGreenplumOutput `yaml:"OUTPUT"`
		Metadata shared.ConfigMetadata        `yaml:"METADATA"`
		Task     ConfigTask                   `yaml:"TASK"`
	} `yaml:"FILE"`
	Schedule shared.ConfigSchedule `yaml:"SCHEDULE"`
	Alert    shared.ConfigAlert    `yaml:"ALERT"`
}

// ParseFileConfigV2 parses ForeignSourceJobConfigV2
func ParseFileConfigV2(data []byte) (*ForeignSourceJobConfigV2, error) {
	config := ForeignSourceJobConfigV2{}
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
	if config.Version != "2" {
		return nil, errors.New("Invalid Version: " + config.Version)
	}
	if config.File.Input.Value == nil {
		return nil, errMissingInputValue
	}
	config.File.Input.Value.Format = strings.ToUpper(config.File.Input.Value.Format)
	meta := config.File.Input.Meta
	if nil != meta {
		if config.File.Input.Value.Format == "CSV" {
			return nil, errCSVNotSupported
		}
		err = meta.Verify()
	}

	return &config, err
}

// buildForeignSourceJobConfigFromV2 converts ForeignSourceJobConfigV2 to ForeignSourceJobConfig for internal use.
func buildForeignSourceJobConfigFromV2(v2 *ForeignSourceJobConfigV2) (cc *ForeignSourceJobConfig, err error) {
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
	c.Source = NewConfigFileSource(v2.File.Input.Source.URL, ConfigExec(v2.File.Input.Source.EXEC))
	c.Metadata = v2.File.Metadata
	c.Output = v2.File.Output
	c.Task = v2.File.Task
	c.Schedule = v2.Schedule
	c.Alert = v2.Alert

	input := &c.Input

	input.ErrorLimit, err = shared.NewErrorLimit(v2.File.Input.ErrorLimit)
	if err != nil {
		return
	}
	input.Filter = v2.File.Input.Filter
	input.Encoding = v2.File.Input.Encoding
	input.Content, err = shared.NewSourceDataFormatterFromConfigInputOption(v2.File.Input.Value)
	if err != nil {
		return
	}
	metaOption := (*shared.ConfigInputOption)(v2.File.Input.Meta)
	input.Meta, err = shared.NewSourceDataFormatterFromConfigInputOption(metaOption)
	if err != nil {
		return
	}
	cc = c
	return
}
