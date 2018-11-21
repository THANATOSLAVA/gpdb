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

var RemoveCmd = &cobra.Command{
	Use:   "remove [job ID]",
	Short: "Remove job from stream server",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errors.New("remove needs a job ID")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		for _, id := range args {
			jobID := &api.JobID{
				ID: id,
			}
			_, err = client.RemoveJob(context.Background(), jobID)
			if err != nil {
				gplog.Info("Error removing %s: %v", id, err)
			} else {
				gplog.Info("Job removed: " + id)
			}
		}
	},
}
