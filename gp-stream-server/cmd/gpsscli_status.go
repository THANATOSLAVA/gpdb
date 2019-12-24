package cmd

import (
	"context"
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

// statusCmd represents the status command
var statusCmd = &cobra.Command{
	Use:   "status [job ID]",
	Short: "Show GPSS job status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()

		conn, err := grpcDial(gpssHost, gpssPort)
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		jobID := args[0]
		resp, err := client.GetJobStatus(context.Background(), &api.GetJobStatusRequest{JobId: jobID})
		gplog.FatalOnError(err)
		printStatus(jobID, resp.Status)
	},
}

func init() {
	gpsscliCmd.AddCommand(statusCmd)

}

func printStatus(jobID string, status *api.JobStatus) {
	msg := fmt.Sprintf("Job %s, status %v, errmsg [%s], time %v", jobID,
		status.GetCode(), status.GetMsg(), ptypes.TimestampString(status.GetTime()))
	fmt.Println(msg)
	gplog.Info(msg)
}
