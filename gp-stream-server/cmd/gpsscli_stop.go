package cmd

import (
	"context"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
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
		initGpsscliLogger()
		conn, err := grpcDial()
		checkErrAndLogExit(err, "grpc dial failed")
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
		gplog.Info(msg)
		return
	}
	if s, ok := status.FromError(err); ok {
		gplog.Info(head+", code: %v, message: %v", s.Code(), s.Message())
	} else {
		checkErrAndLogExit(err, head)
	}
}
