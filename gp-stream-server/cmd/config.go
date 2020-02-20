package cmd

import (
	"strconv"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func GetKafkaConfig(config *kafkaconfig.Config) (*api.KafkaJobConfig, error) {
	req := &api.KafkaJobConfig{
		Gpconn: &api.GreenplumConnection{
			Database: config.DBConnection.Database,
			User:     config.DBConnection.User,
			Password: config.DBConnection.Password,
			Host:     config.DBConnection.Host,
			Port:     int32(config.DBConnection.Port),
		},
		Source: &api.KafkaSource{
			Topic:   config.Source.Topic,
			Brokers: config.Source.Brokers,
		},
		Input: &api.InputConfig{
			Option:     GetInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: GetOutput(&config.Output),
		Commit: &api.CommitConfig{
			MaxRow:   strconv.FormatInt(config.Commit.MaxRow, 10),
			Interval: strconv.FormatInt(config.Commit.Interval, 10),
		},
		Metadata: &api.MetadataConfig{
			Schema: config.Metadata.Schema,
		},
		Poll: &api.PollConfig{
			Timeout:   strconv.FormatInt(config.Poll.Timeout, 10),
			BatchSize: strconv.Itoa(config.Poll.BatchSize),
		},
		Task: &api.TaskConfig{
			BatchSql:      config.Task.BatchSQL,
			BatchInterval: config.Task.BatchInterval,
		},
		Properties: &api.PropertyConfig{
			Prop: config.Properties,
		},
	}
	return req, nil
}

func GetInputOption(option *shared.ConfigInputOption) *api.OptionConfig {
	config := &api.OptionConfig{
		Format:   option.Format,
		Location: int32(option.Location),
	}
	for i := range option.Columns {
		config.Columns = append(config.Columns, &api.Column{
			Name: option.Columns[i].Name,
			Type: option.Columns[i].Type,
		})
	}
	switch option.Format {
	case "KEYVALUE":
		config.KeyValueOption = &api.KeyValueOption{
			Key:   GetInputOption(option.KeyValueOption.KeyOption),
			Value: GetInputOption(option.KeyValueOption.ValueOption),
		}
	case "AVRO":
		config.AvroOption = &api.AvroOption{
			SchemaUrl: option.AvroOption.SchemaURL,
		}
	case "DELIMITED":
		config.DelimitedOption = &api.DelimitedOption{
			Delimiter: option.DelimitedOption.Delimiter,
		}
	case "CUSTOM":
		config.CustomOption = &api.CustomOption{
			Name:     option.CustomOption.Name,
			ParamStr: option.CustomOption.ParamStr,
		}
	}
	return config
}

func GetOutput(output *shared.ConfigOutput) *api.OutputConfig {
	config := &api.OutputConfig{
		Table:  output.Table,
		Schema: output.Schema,
	}

	for i := range output.Mapping {
		config.Mappings = append(config.Mappings, &api.ColumnMap{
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

func GetFileConfig(config *fileconfig.Config) (*api.FileJobConfig, error) {
	req := &api.FileJobConfig{
		Gpconn: &api.GreenplumConnection{
			Database: config.DBConnection.Database,
			User:     config.DBConnection.User,
			Password: config.DBConnection.Password,
			Host:     config.DBConnection.Host,
			Port:     int32(config.DBConnection.Port),
		},
		Source: &api.FileSource{
			Url: config.Source.Url,
		},
		Input: &api.InputConfig{
			Option:     GetInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: GetOutput(&config.Output),
		Metadata: &api.MetadataConfig{
			Schema: config.Metadata.Schema,
		},
	}
	return req, nil
}
