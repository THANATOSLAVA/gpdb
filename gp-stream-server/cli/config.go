package main

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

func GetConfig(configFile string) *api.JobConfig {
	config := common.ParseConfig(configFile)
	gplog.Debug("config: %v", config)
	req := &api.JobConfig{
		Database: config.Database,
		User:     config.User,
		Host:     config.Host,
		Port:     int32(config.Port),
		Kafka: &api.KafkaConfig{
			Input: &api.InputConfig{
				Source: &api.KafkaSource{
					Topic:   config.Kafka.Input.Source.Topic,
					Brokers: config.Kafka.Input.Source.Brokers,
				},
				Option:     GetKafkaInputOption(&config.Kafka.Input.Option),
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
		},
	}
	return req
}
