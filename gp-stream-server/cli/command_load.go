package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var qeof bool
var verbose bool
var forceResetEarliest bool
var forceResetLatest bool

func GetKafkaInputOption(option *common.ConfigKafkaInputOption) *api.OptionConfig {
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

func GetKafkaOutput(output *common.ConfigKafkaOutput) *api.OutputConfig {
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
	return config
}

var LoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		if verbose {
			gplog.SetVerbosity(gplog.LOGDEBUG)
		}

		//TODO:ParseConfig returns a api.JobConfig is better
		req := GetConfig(args[0])
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		req.QuitAtEOF = qeof
		req.ForceResetEarliest = forceResetEarliest
		req.ForceResetLatest = forceResetLatest
		job, err := client.SubmitJob(context.Background(), req)
		gplog.FatalOnError(err)
		gplog.Info("JobID: %v", job.ID)

		if qeof {
			status, _ := client.WaitJob(context.Background(), job)
			if status != nil {
				gplog.Info(status.Msg)
			}
		}
	},
}

func init() {
	LoadCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug log")
	LoadCmd.PersistentFlags().BoolVar(&qeof, "quit-at-eof", false, "gpkafka load will quit after reading kafka EOF")
	LoadCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpkafka load will continue to load from earliest available message")
	LoadCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpkafka load will continue to load from new messages")
	LoadCmd.PersistentFlags().StringVar(&gpssHost, "gpss-host", "127.0.0.1", "gpss host address")
	LoadCmd.PersistentFlags().StringVar(&gpssPort, "gpss-port", "5000", "gpss host port")
}
