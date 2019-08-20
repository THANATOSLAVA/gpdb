package main

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func GetConfig(configFile string) *api.JobConfig {
	config := kafkaconfig.ParseConfig(configFile)
	req := &api.JobConfig{
		Database: config.Database,
		User:     config.User,
		Password: config.Password,
		Host:     config.Host,
		Port:     int32(config.Port),
		Kafka: &api.KafkaConfig{
			Input: &api.InputConfig{
				Source: &api.KafkaSource{
					Topic:      config.Kafka.Input.Source.Topic,
					Brokers:    config.Kafka.Input.Source.Brokers,
					Encryption: config.Kafka.Input.Source.Encryption,
				},
				Option:     GetKafkaInputOption(&config.Kafka.Input.Option),
				Filter:     config.Kafka.Input.Filter,
				ErrorLimit: config.Kafka.Input.ErrorLimit,
			},
			Output: GetKafkaOutput(&config.Kafka.Output),
			Commit: &api.CommitConfig{
				MaxRow:   config.Kafka.Commit.MaxRow,
				Interval: config.Kafka.Commit.Interval,
			},
			Metadata: &api.MetadataConfig{
				Schema: config.Kafka.Metadata.Schema,
			},
			Poll: &api.PollConfig{
				Timeout:   config.Kafka.Poll.Timeout,
				BatchSize: config.Kafka.Poll.BatchSize,
			},
			Task: &api.TaskConfig{
				BatchSQL:      config.Kafka.Task.BatchSQL,
				BatchInterval: config.Kafka.Task.BatchInterval,
			},
			Properties: &api.PropertyConfig{
				Prop: config.Kafka.Properties,
			},
		},
	}
	return req
}

func GetKafkaInputOption(option *kafkaconfig.ConfigKafkaInputOption) *api.OptionConfig {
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
			Key:   GetKafkaInputOption(option.KeyValueOption.KeyOption),
			Value: GetKafkaInputOption(option.KeyValueOption.ValueOption),
		}
	case "AVRO":
		config.AvroOption = &api.AvroOption{
			SchemaURL: option.AvroOption.SchemaURL,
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

func GetKafkaOutput(output *kafkaconfig.ConfigKafkaOutput) *api.OutputConfig {
	config := &api.OutputConfig{
		Table:  output.Table,
		Schema: output.Schema,
	}

	for i := range output.Mapping {
		config.Mapping = append(config.Mapping, &api.ColumnMap{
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
