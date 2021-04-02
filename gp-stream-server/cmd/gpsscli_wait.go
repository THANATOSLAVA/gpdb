package cmd

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

// waitCmd represents the wait command
var waitCmd = &cobra.Command{
	Use:   "wait <job name | job ID>",
	Short: "Wait a gpss job until stop",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		identifier := args[0]
		//check if job exists by name
		res, err := waitJob(identifier, client)
		checkErrAndLogExit(err, "wait job failed")
		handleWaitJobResponse(identifier, res.Status)
	},
}

func waitJob(identifier string, client jobapi.JobServiceClient) (*jobapi.WaitJobResponse, error) {
	req := &jobapi.WaitJobRequest{}
	req.JobIdentifier = newJobIdentifierByName(identifier)
	res, err := client.WaitJob(context.Background(), req)
	return res, err
}

func handleWaitJobResponse(id string, status *jobapi.JobStatus) {
	gpss.Glogger.Debugf("Wait a job: %v, status %v", id, status.Code)
	if status.GetCode() == jobapi.JobStatusCode_JOB_ERROR {
		err := errors.Errorf("wait job errMsg: %s", status.Msg)
		checkErrAndLogExit(err, "handleWaitJobResponse")
	}
}

func init() {
	gpsscliCmd.AddCommand(waitCmd)
}
