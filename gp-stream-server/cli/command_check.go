package main

import (
	//. "github.com/pivotal/gp-stream-server/kafkaload/common"
	"context"
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var CheckCmd = &cobra.Command{
	Use:   "check [config file]",
	Short: "check gpkafka load history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("check needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()
		if verbose {
			gplog.SetVerbosity(gplog.LOGDEBUG)
		}

		config := GetConfig(args[0])
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		req := &api.HistoryRequest{
			Config: config,
		}
		switch checkHistoryMode {
		case "latest":
			req.Mode = api.HistoryRequestMode_Latest
		case "all":
			req.Mode = api.HistoryRequestMode_All
		default:
			req.Mode = api.HistoryRequestMode_Default
		}
		history, err := client.GetLoadHistory(context.Background(), req)
		if err != nil {
			gplog.Fatal(err, "Get history failed")
		}

		fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
		for _, record := range history.Records {
			fmt.Printf("%v\t%v\t%v\t%v\t%v\n", record.PartitionID,
				ptypes.TimestampString(record.StartTime), ptypes.TimestampString(record.EndTime),
				record.BeginOffset, record.EndOffset)
		}
	},
}

var checkHistoryMode string

func init() {
	CheckCmd.PersistentFlags().StringVar(&checkHistoryMode, "show-commit-history", "latest",
		"all: print all commit history\nlatest: print commit history of last batch\n")
}
