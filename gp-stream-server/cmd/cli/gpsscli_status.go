package cli

import (
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"

	//nolint:staticcheck
	"github.com/golang/protobuf/ptypes"
	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

// statusCmd represents the status command
var statusCmd = &cobra.Command{
	Use:   "status [job name | job ID]",
	Short: "Show GPSS job status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		resp, err := getJobStatus(args[0], client)
		cmdcommon.CheckErrAndLogExit(err, "get job status failed")
		PrintStatus(args[0], resp.Status)
	},
}

func init() {
	gpsscliCmd.AddCommand(statusCmd)

}

func getJobStatus(identifier string, client api.JobServiceClient) (*api.GetJobStatusResponse, error) {
	req := &api.GetJobStatusRequest{}
	req.JobIdentifier = NewJobIdentifierByName(identifier)
	resp, err := client.GetJobStatus(context.Background(), req)
	return resp, err
}

func PrintStatus(identifier string, status *api.JobStatus) {
	//nolint:staticcheck
	msg := fmt.Sprintf("Job %s, status %v, errmsg [%s], time %v", identifier,
		status.GetCode(), status.GetMsg(), ptypes.TimestampString(status.GetTime()))
	gpss.Glogger.Info(msg)
}
