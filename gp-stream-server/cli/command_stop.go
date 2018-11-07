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

var StopCmd = &cobra.Command{
	Use:   "stop [job ID]",
	Short: "Stop the a gpss job",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs a job ID")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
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
		status, err := client.StopJob(context.Background(), jobID)
		gplog.FatalOnError(err)
		gplog.Info("Stop a job: %v, status %v", jobID.ID, status.Code)
		gplog.Info(status.Msg)

		//client.WaitJob(context.Background(), job)
	},
}

func init() {
	StopCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "enable debug log")
	StopCmd.PersistentFlags().StringVar(&gpssHost, "gpss-host", "127.0.0.1", "gpss host address")
	StopCmd.PersistentFlags().StringVar(&gpssPort, "gpss-port", "5000", "gpss host port")
}
