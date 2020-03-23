package cmd

import (
	"context"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
)

var removeCmd = &cobra.Command{
	Use:   "remove [job ID]",
	Short: "Remove job from stream server",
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

		for _, jobID := range args {
			_, err = client.RemoveJob(context.Background(), &jobapi.RemoveJobRequest{JobId: jobID})
			if err != nil {
				gplog.Info("Error removing %s: %v", jobID, err)
			} else {
				gplog.Info("Job removed: " + jobID)
			}
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(removeCmd)
}
