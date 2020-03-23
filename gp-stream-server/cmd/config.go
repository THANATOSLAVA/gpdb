package cmd

import (
	"strconv"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
)

func GetKafkaConfig(config *kafkaconfig.Config) (*jobapi.KafkaJobConfig, error) {
	req := &jobapi.KafkaJobConfig{
		Gpconn: &jobapi.GreenplumConnection{
			Database: config.DBConnection.Database,
			User:     config.DBConnection.User,
			Password: config.DBConnection.Password,
			Host:     config.DBConnection.Host,
			Port:     int32(config.DBConnection.Port),
		},
		Source: &jobapi.KafkaSource{
			Topic:   config.Source.Topic,
			Brokers: config.Source.Brokers,
		},
		Input: &jobapi.InputConfig{
			Option:     GetInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: GetOutput(&config.Output),
		Commit: &jobapi.CommitConfig{
			MaxRow:   strconv.FormatInt(config.Commit.MaxRow, 10),
			Interval: strconv.FormatInt(config.Commit.Interval, 10),
		},
		Metadata: &jobapi.MetadataConfig{
			Schema: config.Metadata.Schema,
		},
		Poll: &jobapi.PollConfig{
			Timeout:   strconv.FormatInt(config.Poll.Timeout, 10),
			BatchSize: strconv.Itoa(config.Poll.BatchSize),
		},
		Task: &jobapi.TaskConfig{
			BatchSql:      config.Task.BatchSQL,
			BatchInterval: config.Task.BatchInterval,
		},
		Properties: &jobapi.PropertyConfig{
			Prop: config.Properties,
		},
	}
	return req, nil
}

func GetInputOption(option *shared.ConfigInputOption) *jobapi.OptionConfig {
	config := &jobapi.OptionConfig{
		Format:   option.Format,
		Location: int32(option.Location),
	}
	for i := range option.Columns {
		config.Columns = append(config.Columns, &jobapi.Column{
			Name: option.Columns[i].Name,
			Type: option.Columns[i].Type,
		})
	}
	switch option.Format {
	case "KEYVALUE":
		config.KeyValueOption = &jobapi.KeyValueOption{
			Key:   GetInputOption(option.KeyValueOption.KeyOption),
			Value: GetInputOption(option.KeyValueOption.ValueOption),
		}
	case "AVRO":
		config.AvroOption = &jobapi.AvroOption{
			SchemaUrl: option.AvroOption.SchemaURL,
		}
	case "DELIMITED":
		config.DelimitedOption = &jobapi.DelimitedOption{
			Delimiter: option.DelimitedOption.Delimiter,
		}
	case "CUSTOM":
		config.CustomOption = &jobapi.CustomOption{
			Name:     option.CustomOption.Name,
			ParamStr: option.CustomOption.ParamStr,
		}
	}
	return config
}

func GetOutput(output *shared.ConfigOutput) *jobapi.OutputConfig {
	config := &jobapi.OutputConfig{
		Table:  output.Table,
		Schema: output.Schema,
	}

	for i := range output.Mapping {
		config.Mappings = append(config.Mappings, &jobapi.ColumnMap{
			Name:       output.Mapping[i].Name,
			Expression: output.Mapping[i].Expression,
		})
	}

	config.Mode = output.Mode
	config.MatchColumns = output.MatchColumns
	config.UpdateColumns = output.UpdateColumns
	config.UpdateCondition = output.UpdateCondition
	return config
}

func GetFileConfig(config *fileconfig.Config) (*jobapi.FileJobConfig, error) {
	req := &jobapi.FileJobConfig{
		Gpconn: &jobapi.GreenplumConnection{
			Database: config.DBConnection.Database,
			User:     config.DBConnection.User,
			Password: config.DBConnection.Password,
			Host:     config.DBConnection.Host,
			Port:     int32(config.DBConnection.Port),
		},
		Source: &jobapi.FileSource{
			Url: config.Source.Url,
		},
		Input: &jobapi.InputConfig{
			Option:     GetInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: GetOutput(&config.Output),
		Metadata: &jobapi.MetadataConfig{
			Schema: config.Metadata.Schema,
		},
	}
	return req, nil
}
