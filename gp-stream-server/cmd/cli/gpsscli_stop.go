package cli

import (
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"
	"strings"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

var (
	stopAll          bool
	stopCmdFlagsInit sync.Once
)

var stopCmd = &cobra.Command{
	Use:   "stop [job name | job ID]",
	Short: "Stop a gpss job or all jobs",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !stopAll {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		pclient := api.NewPublicClient(conn)
		failedJobs := make([]*api.JobResponse, 0)
		if stopAll {
			req := &api.StopAllJobRequest{}
			resp, err := client.StopAllJobs(context.Background(), req)
			if err != nil {
				checkRPCError(err, "RPC error on stopping jobs")
			}
			printJobs(resp.SuccessJobs, true)
			printJobs(resp.FailedJobs, false)
			printResp(resp)
			failedJobs = append(failedJobs, resp.FailedJobs...)
		} else {
			req := &api.StopJobRequest{}
			var head string
			for _, identifier := range args {
				head = stopJobFailedMessage(identifier)
				req.JobIdentifier = NewJobIdentifierByName(identifier)
				resp, err := pclient.StopJob(context.Background(), req)
				if err != nil {
					checkRPCError(err, head)
				}
				if len(resp.FailedJobs) == 0 {
					// success
					msg := StopJobSuccessMessage(identifier)
					gpss.Glogger.Info(msg)
				} else {
					gpss.Glogger.Errorf("%s, reason: %s\n", head, resp.FailedJobs[0].GetFailedReason())
					failedJobs = append(failedJobs, resp.FailedJobs...)
				}
			}
		}
		if len(failedJobs) > 0 {
			os.Exit(cmdcommon.JobError)
		}
	},
}

func printJobs(jobResp []*api.JobResponse, isSuccessJob bool) {
	if len(jobResp) > 0 {
		JobNames := make([]string, 0)
		for _, jobResp := range jobResp {
			JobNames = append(JobNames, jobResp.GetJobName())
		}
		if isSuccessJob {
			gpss.Glogger.Infof("stop the following jobs successfully: %s ", strings.Join(JobNames, ", "))
		} else {
			gpss.Glogger.Infof("stop the following jobs failed: %s ", strings.Join(JobNames, ", "))
		}
	}
}

func init() {
	gpsscliCmd.AddCommand(stopCmd)
	initStopCmdFlags()
}

func initStopCmdFlags() {
	stopCmdFlagsInit.Do(func() {
		stopCmd.PersistentFlags().BoolVar(&stopAll, cmdcommon.FlagNameAll.String(), false, "stop all jobs")
	})
}

// StopJobSuccessMessage return the success message of the stop
func StopJobSuccessMessage(jobIdentifier string) string {
	return fmt.Sprintf("stop job: %s success", jobIdentifier)
}

// stopJobFailedMessage returns the failure message of the stop
func stopJobFailedMessage(jobIdentifier string) string {
	return fmt.Sprintf("stop job: %s failed", jobIdentifier)
}
