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
		if len(args) == 0 {
			return errLackOfConfigFile
		}

		if len(args) > 1 && jobName != "" {
			return errSetJobNameWithMultipleJobConfigs
		}

		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		//connect to gpss
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)

		errMessagesCount := 0
		for _, jobConfigPath := range args {
			jobName = determineJobName(jobConfigPath, jobName)
			submitRes, err := submitJob(jobConfigPath, client)
			if err != nil {
				gpss.Glogger.Errorf("SubmitJob failed, err: %v\n", err)
				errMessagesCount += 1
				continue
			}
			jobName = submitRes.JobName
			//start a job
			startReq, err := newStartJobRequestByName(jobName)
			if err != nil {
				gpss.Glogger.Errorf("newStartJobRequestByName failed, err: %v\n", err)
				errMessagesCount += 1
				continue
			}

			resp, err := client.StartJob(context.Background(), startReq)
			if err != nil {
				gpss.Glogger.Errorf("start job %s failed, err: %v\n", jobName, err)
				errMessagesCount += 1
				continue
			}

			for _, jobResponse := range resp.FailedJobs {
				gpss.Glogger.Errorf("start job %s failed, reason: %s\n",
					jobResponse.GetJobName(), jobResponse.GetFailedReason())
			}

			if len(resp.FailedJobs) > 0 {
				errMessagesCount += 1
				continue
			}

			// only print progress information when submitting one job
			if len(args) == 1 {
				gpss.Glogger.Infof(MessageJobIDPrefix+"%v", jobName)
				status, err := getProgress(jobName, client, enablePartition)
				if err != nil {
					gpss.Glogger.Errorf("get progress info, err: %v\n", err)
					os.Exit(2)
				}

				if status.Code == jobapi.JobStatusCode_JOB_ERROR {
					_, _ = waitJob(jobName, client)
					os.Exit(1)
				}
			} else {
				gpss.Glogger.Warningf("do not print progress information when submitting multiple jobs")
			}
			// reset jobName for next job when submitting multiple jobs at one time
			jobName = ""
		}

		if errMessagesCount > 0 {
			os.Exit(2)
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
