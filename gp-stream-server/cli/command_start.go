package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload"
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

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		req := &api.StartJobRequest{}
		req.QuitAtEOF = qeof
		err = setResetFlages(req)
		gplog.FatalOnError(err)
		req.JobID = &api.JobID{ID: args[0]}
		req.NoReuse = noReuse
		req.RandomExternalTable = randomExt
		_, err = client.StartJob(context.Background(), req)
		gplog.FatalOnError(err)
		gplog.Info("JobID: %v is started", args[0])
	},
}

var (
	errMsgTooManyForceResets = errors.New("too many force reset flags")
)

// setResetFlages set force reset flag, if there are more than one force reset flag, an error is return
func setResetFlages(req *api.StartJobRequest) error {
	var forceNum int
	var forceReset = new(api.ForceReset)
	defer func() {
		if forceNum != 1 {
			forceReset = nil
		}
		req.ForceReset = forceReset
	}()
	if forceResetEarliest {
		forceReset.Type = kafkaload.JobOffsetTypeFromEarliest
		forceNum++
	}
	if forceResetLatest {
		forceReset.Type = kafkaload.JobOffsetTypeFromLatest
		forceNum++
	}
	if forceResetTimestamp != "" {
		forceReset.Type = kafkaload.JobOffsetTypeFromTimestamp
		forceReset.Value = forceResetTimestamp
		forceNum++
	}
	if forceNum > 1 {
		return errMsgTooManyForceResets
	}
	return nil
}

func init() {
	StartCmd.PersistentFlags().BoolVar(&qeof, "quit-at-eof", false, "gpss job will quit after reading kafka EOF")
	StartCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpss job will continue to load from earliest available message")
	StartCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpss job will continue to load from new messages")
	StartCmd.PersistentFlags().StringVar(&forceResetTimestamp, "force-reset-timestamp", "", "gpss job will continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format")
	StartCmd.PersistentFlags().BoolVar(&noReuse, "no-reuse", false, "gpss job will not reuse the existing external table")
	StartCmd.PersistentFlags().BoolVar(&randomExt, "random-external-table", false, "gpss job will choose random name for external table and drop it when quit")
	StartCmd.PersistentFlags().MarkHidden("random-external-table")
}
