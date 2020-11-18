package cmd

import (
	"context"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/status"
)

var stopCmd = &cobra.Command{
	Use:   "stop [job name | job ID]",
	Short: "Stop a gpss job",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		stopJob(args[0], client)
	},
}

func init() {
	gpsscliCmd.AddCommand(stopCmd)
}

// StopJobSuccessMessage return the success message of the stop
func StopJobSuccessMessage(jobIdentifier string) string {
	return fmt.Sprintf("stop job: %s success", jobIdentifier)
}

// stopJobFailedMessage returns the failure message of the stop
func stopJobFailedMessage(jobIdentifier string) string {
	return fmt.Sprintf("stop job: %s failed", jobIdentifier)
}

func stopJob(identifier string, client jobapi.JobServiceClient) {
	var head = stopJobFailedMessage(identifier)
	req := &jobapi.StopJobRequest{}
	req.JobIdentifier = getJobIdentifier(identifier, client)
	_, err := client.StopJob(context.Background(), req)
	if nil == err {
		msg := StopJobSuccessMessage(identifier)
		gpss.Glogger.Info(msg)
		return
	}
	if s, ok := status.FromError(err); ok {
		gpss.Glogger.Infof(head+", code: %v, message: %v", s.Code(), s.Message())
	} else {
		checkErrAndLogExit(err, head)
	}
}
