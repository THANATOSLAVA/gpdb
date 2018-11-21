package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var StartCmd = &cobra.Command{
	Use:   "start [job name]",
	Short: "Start loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("Job name is needed")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()
		if verbose {
			gplog.SetVerbosity(gplog.LOGDEBUG)
		}

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		req := &api.StartJobRequest{}
		req.QuitAtEOF = qeof
		req.ForceResetEarliest = forceResetEarliest
		req.ForceResetLatest = forceResetLatest
		req.JobID = &api.JobID{ID: args[0]}
		_, err = client.StartJob(context.Background(), req)
		gplog.FatalOnError(err)
		gplog.Info("JobID: %v is started", args[0])
	},
}

func init() {
	StartCmd.PersistentFlags().BoolVar(&qeof, "quit-at-eof", false, "gpkafka load will quit after reading kafka EOF")
	StartCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpkafka load will continue to load from earliest available message")
	StartCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpkafka load will continue to load from new messages")
}
