package cli

import (
	"context"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

var (
	showProgress     bool
	loadCmdFlagsInit sync.Once
)

var cliLoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfConfigFile
		}

		if len(args) > 1 && JobName != "" {
			return errSetJobNameWithMultipleJobConfigs
		}

		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		//connect to gpss
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		pclient := api.NewPublicClient(conn)

		errMessagesCount := 0
		configJobName := JobName

		for _, jobConfigPath := range args {
			JobName = DetermineJobName(jobConfigPath, configJobName)
			// Only gpsscli load one job, configJobName maybe not empty, so it's
			// safe to set confgiJobName to empty after it is used.
			configJobName = ""
			submitRes, err := submitJob(jobConfigPath, pclient)
			if err != nil {
				gpss.Glogger.Errorf("SubmitJob named %s with config %s failed, err: %v\n", JobName, jobConfigPath, err)
				errMessagesCount++
				continue
			}
			JobName = submitRes.JobName
			jobID := submitRes.JobId
			//start a job
			startReq, err := NewStartJobRequestByName(JobName)
			if err != nil {
				gpss.Glogger.Errorf("NewStartJobRequestByName failed, err: %v\n", err)
				errMessagesCount++
				continue
			}

			resp, err := pclient.StartJob(context.Background(), startReq)
			if err != nil {
				gpss.Glogger.Errorf("start job %s failed, err: %v\n", JobName, err)
				errMessagesCount++
				continue
			}

			for _, jobResponse := range resp.FailedJobs {
				gpss.Glogger.Errorf("start job %s failed, reason: %s",
					jobResponse.GetJobName(), jobResponse.GetFailedReason())
			}

			if len(resp.FailedJobs) > 0 {
				errMessagesCount++
				continue
			}

			// only print progress information when submitting one job and with --show flag
			if showProgress {
				if len(args) == 1 {
					gpss.Glogger.Infof(MessageJobIDPrefix+"%v", jobID)
					status, err := getProgress(JobName, client, EnablePartition)
					if err != nil {
						gpss.Glogger.Errorf("get progress info, err: %v", err)
						os.Exit(cmdcommon.InternalError)
					}

					if status.Code == api.JobStatusCode_JOB_ERROR {
						os.Exit(cmdcommon.JobError)
					}
				} else {
					gpss.Glogger.Warningf("do not prints progress information when submitting multiple jobs")
				}
			} else {
				if EnablePartition {
					gpss.Glogger.Warning("flag --partition should with --show for load command")
				}
				gpss.Glogger.Infof("job %s is started", JobName)
			}
		}

		if errMessagesCount > 0 {
			os.Exit(cmdcommon.InternalError)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(cliLoadCmd)
	startCmdFlags := GetStartCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(startCmdFlags)
	submitCmdFlags := GetSubmitCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(submitCmdFlags)
	progressCmdFlags := GetProgressCmdFlags()
	cliLoadCmd.PersistentFlags().AddFlagSet(progressCmdFlags)
	initLoadCmdFlags()
}

func initLoadCmdFlags() {
	loadCmdFlagsInit.Do(func() {
		cliLoadCmd.PersistentFlags().BoolVarP(&showProgress, cmdcommon.FlagNameShow.String(), "s", false, "show loading progress")
	})
}
