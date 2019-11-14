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

var stopEOF bool

var StopCmd = &cobra.Command{
	Use:   "stop [job ID]",
	Short: "Stop a gpss job",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("stop command needs a job ID")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		jobID := args[0]
		req := &api.StopJobRequest{}
		req.JobId = jobID
		if stopEOF {
			req.Mode = api.StopMode_STOP_EOF
		} else {
			req.Mode = api.StopMode_STOP_IMMEDIATELY
		}
		res, err := client.StopJob(context.Background(), req)
		gplog.FatalOnError(err)
		status := res.Status
		gplog.Info("Stop a job: %v, status %v", jobID, status.Code)
		if status.Msg != "" {
			gplog.Info(status.Msg)
		}
	},
}

func init() {
	StopCmd.PersistentFlags().BoolVar(&stopEOF, "quit-at-eof", false, "gpss job will quit after reading kafka EOF")
}
