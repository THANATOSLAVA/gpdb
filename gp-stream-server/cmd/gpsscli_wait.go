package cmd

import (
	"context"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

// waitCmd represents the wait command
var waitCmd = &cobra.Command{
	Use:   "wait <jobID>",
	Short: "Wait a gpss job until stop",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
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
		res, err := client.WaitJob(context.Background(), &jobapi.WaitJobRequest{JobId: jobID})
		gplog.FatalOnError(err)
		handleWaitJobResponse(jobID, res.Status)
	},
}

func handleWaitJobResponse(id string, status *jobapi.JobStatus) {
	gplog.Debug("Wait a job: %v, status %v", id, status.Code)
	if status.Msg != "" {
		gplog.FatalOnError(errors.Errorf("Wait job errMsg: %s", status.Msg))
	}
}

func init() {
	gpsscliCmd.AddCommand(waitCmd)
}
