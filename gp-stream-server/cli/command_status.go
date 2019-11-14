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

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		jobID := args[0]
		getStatus(jobID, client)
	},
}

func getStatus(jobID string, client api.GpkafkaClient) *api.JobStatus {
	resp, err := client.GetJobStatus(context.Background(), &api.GetJobStatusRequest{JobId: jobID})
	gplog.FatalOnError(err)
	stat := resp.Status
	gplog.Info("Job %s, status %v, errmsg [%s], time %v", jobID,
		stat.GetCode(), stat.GetMsg(), ptypes.TimestampString(stat.GetTime()))
	return stat
}
