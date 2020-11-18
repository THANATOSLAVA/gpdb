package cmd

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
)

var removeCmd = &cobra.Command{
	Use:   "remove [job name | job ID]",
	Short: "Remove job from stream server",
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

		for _, identifier := range args {
			req := &jobapi.RemoveJobRequest{}
			req.JobIdentifier = getJobIdentifier(identifier, client)
			_, err := client.RemoveJob(context.Background(), req)
			if err != nil {
				gpss.Glogger.Infof("Error removing %s: %v", identifier, err)
			} else {
				gpss.Glogger.Info("Job removed: " + identifier)
			}
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(removeCmd)
}
