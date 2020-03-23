package cmd

import (
	"context"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
)

var cliLoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfConfigFile
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		//connect to gpss
		conn, err := grpcDial()
		gplog.FatalOnError(err)
		client := jobapi.NewJobServiceClient(conn)

		//submit job
		submitReq, err := newSubmitReq(args[0])
		gplog.FatalOnError(err)
		submitRes, err := client.SubmitJob(context.Background(), submitReq)
		gplog.FatalOnError(err)
		jobID := submitRes.JobId
		//start a job
		startReq, err := newStartJobRequestByID(jobID)
		_, err = client.StartJob(context.Background(), startReq)
		gplog.FatalOnError(err)
		gplog.Info(MessageJobIDPrefix+"%v", jobID)
		status := getProgress(jobID, client, enablePartition)
		if status.Code == jobapi.JobStatusCode_JOB_ERROR {
			client.WaitJob(context.Background(), &jobapi.WaitJobRequest{JobId: jobID})
			os.Exit(1)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(cliLoadCmd)
	startCmdFlags := getStartCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(startCmdFlags)
	submitCmdFlags := getSubmitCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(submitCmdFlags)
	progressCmdFlags := getProgressCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(progressCmdFlags)
}
