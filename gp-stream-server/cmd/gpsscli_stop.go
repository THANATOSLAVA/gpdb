package cmd

import (
	"context"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
)

var (
	stopEOF          bool
	stopCmdFlagsInit sync.Once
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
		gplog.FatalOnError(err)
		client := jobapi.NewJobServiceClient(conn)
		stopJob(args[0], client)
	},
}

func init() {
	gpsscliCmd.AddCommand(stopCmd)
	initStopCmdFlags()
}

func initStopCmdFlags() {
	stopCmdFlagsInit.Do(func() {
		stopCmd.PersistentFlags().BoolVar(&stopEOF, FlagNameQeof.String(), false, "gpss job will quit after reading kafka EOF")
	})
}

func stopJob(identifier string, client jobapi.JobServiceClient) {
	req := &jobapi.StopJobRequest{}
	req.JobIdentifier = getJobIdentifier(identifier, client)
	if stopEOF {
		req.Mode = jobapi.StopMode_STOP_EOF
	} else {
		req.Mode = jobapi.StopMode_STOP_IMMEDIATELY
	}
	res, err := client.StopJob(context.Background(), req)
	checkErrAndLogExit(err, "Stop a job failed")
	status := res.Status
	gplog.Info("Stop a job: %v, status %v", identifier, status.Code)
	if status.Msg != "" {
		gplog.Info(status.Msg)
	}
}
