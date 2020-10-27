package cmd

import (
	"context"
	"os"

	gpss "github.com/pivotal/gp-stream-server"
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
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		jobName = determineJobName(args[0], jobName)
		submitRes, err := submitJob(args[0], client)
		checkErrAndLogExit(err, "submit job failed")
		jobName := submitRes.JobName
		//start a job
		startReq, err := newStartJobRequestByName(jobName)
		checkErrAndLogExit(err, "newStartJobRequestByName failed")

		resp, err := client.StartJob(context.Background(), startReq)
		checkErrAndLogExit(err, "start job failed")

		err = checkStartJobResponse(resp)
		checkErrAndLogExit(err, "start job failed")

		gpss.Glogger.Infof(MessageJobIDPrefix+"%v", jobName)
		status := getProgress(jobName, client, enablePartition)
		if status.Code == jobapi.JobStatusCode_JOB_ERROR {
			_, _ = waitJob(jobName, client)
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
