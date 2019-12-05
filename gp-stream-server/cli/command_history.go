package main

import (
	"context"
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var HistoryCmd = &cobra.Command{
	Use:   "history [config file]",
	Short: "show gpsscli job history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("History needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()

		config, err := jobconfig.ParseConfig(args[0])
		gplog.FatalOnError(err)
		if config.Kafka == nil {
			gplog.Fatal(errors.New("history command can only be used for kafka job"), "")
		}
		kconf, err := GetKafkaConfig(config.Kafka)
		gplog.FatalOnError(err)
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		req := &api.GetLoadHistoryRequest{
			Config: &api.JobConfig{
				Kafka: kconf,
			},
		}
		switch checkHistoryMode {
		case "latest":
			req.Mode = api.HistoryRequestMode_REQUEST_LATEST
		case "all":
			req.Mode = api.HistoryRequestMode_REQUEST_ALL
		default:
			req.Mode = api.HistoryRequestMode_REQUEST_DEFAULT
		}
		res, err := client.GetLoadHistory(context.Background(), req)
		if err != nil {
			gplog.Fatal(err, "Get history failed")
		}

		fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
		for _, record := range res.Records {
			fmt.Printf("%v\t%v\t%v\t%v\t%v\n", record.PartitionId,
				ptypes.TimestampString(record.StartTime), ptypes.TimestampString(record.EndTime),
				record.BeginOffset, record.EndOffset)
		}
	},
}

var checkHistoryMode string

func init() {
	HistoryCmd.PersistentFlags().StringVar(&checkHistoryMode, "show-commit-history", "latest",
		"all: print all commit history\nlatest: print commit history of last batch\n")
}
