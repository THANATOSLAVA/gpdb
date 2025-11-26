package cli

import (
	"context"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

// waitCmd represents the wait command
var waitCmd = &cobra.Command{
	Use:    "wait <job name | job ID>",
	Short:  "Wait a gpss job until stop",
	Hidden: true,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		identifier := args[0]
		//check if job exists by name
		res, err := waitJob(identifier, client)
		cmdcommon.CheckErrAndLogExit(err, "wait job failed")
		handleWaitJobResponse(identifier, res.Status)
	},
}

func waitJob(identifier string, client api.JobServiceClient) (*api.WaitJobResponse, error) {
	req := &api.WaitJobRequest{}
	req.JobIdentifier = NewJobIdentifierByName(identifier)
	res, err := client.WaitJob(context.Background(), req)
	return res, err
}

func handleWaitJobResponse(id string, status *api.JobStatus) {
	gpss.Glogger.Debugf("Wait a job: %v, status %v", id, status.Code)
	if status.GetCode() == api.JobStatusCode_JOB_ERROR {
		err := errors.Errorf("wait job errMsg: %s", status.Msg)
		cmdcommon.CheckErrAndLogExit(err, "handleWaitJobResponse")
	}
}

func init() {
	gpsscliCmd.AddCommand(waitCmd)
}
