package cmd

import (
	"context"
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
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

		conn, err := grpcDial()
		gplog.FatalOnError(err)
		client := jobapi.NewJobServiceClient(conn)
		jobID := args[0]
		resp, err := client.GetJobStatus(context.Background(), &jobapi.GetJobStatusRequest{JobId: jobID})
		gplog.FatalOnError(err)
		printStatus(jobID, resp.Status)
	},
}

func init() {
	gpsscliCmd.AddCommand(statusCmd)

}

func printStatus(jobID string, status *jobapi.JobStatus) {
	msg := fmt.Sprintf("Job %s, status %v, errmsg [%s], time %v", jobID,
		status.GetCode(), status.GetMsg(), ptypes.TimestampString(status.GetTime()))
	gplog.Info(msg)
}
