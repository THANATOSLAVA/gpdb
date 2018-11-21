package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var StatusCmd = &cobra.Command{
	Use:   "status [job ID]",
	Short: "Show GPSS job the status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("status needs a job ID")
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
		jobID := &api.JobID{
			ID: args[0],
		}
		stat, err := client.GetJobStatus(context.Background(), jobID)
		gplog.FatalOnError(err)
		gplog.Info("Job %s, status %v, time %v", jobID.GetID(), stat.Code, ptypes.TimestampString(stat.Time))
	},
}

func init() {
	StatusCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug log")
}
