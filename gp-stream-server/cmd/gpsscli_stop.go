package cmd

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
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
		client := jobapi.NewJobServiceClient(conn)
		if stopAll {
			stopAllJob(client)
		} else {
			stopJob(args[0], client)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(stopCmd)
	initStopCmdFlags()
}

func initStopCmdFlags() {
	stopCmdFlagsInit.Do(func() {
		stopCmd.PersistentFlags().BoolVar(&stopAll, FlagNameAll.String(), false, "stop all jobs")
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

func stopJob(identifier string, client jobapi.JobServiceClient) {
	var head = stopJobFailedMessage(identifier)
	req := &jobapi.StopJobRequest{}
	req.JobIdentifier = getJobIdentifier(identifier, client)
	resp, err := client.StopJob(context.Background(), req)
	if err != nil {
		checkRPCError(err, head)
	}
	if len(resp.FailedJobs) == 0 {
		// success
		msg := StopJobSuccessMessage(identifier)
		gpss.Glogger.Info(msg)
		return
	} else {
		// fail to stop
		fmt.Printf("%s, reason: %s", head, resp.FailedJobs[0].GetFailedReason())
		os.Exit(2)
	}
}

func stopAllJob(client jobapi.JobServiceClient) {
	req := &jobapi.StopAllJobRequest{}
	resp, err := client.StopAllJobs(context.Background(), req)
	if err != nil {
		checkRPCError(err, "RPC error on stopping jobs")
	}
	if len(resp.SuccessJobs) > 0 {
		successJobs := make([]string, 0)
		for _, jobResp := range resp.SuccessJobs {
			successJobs = append(successJobs, jobResp.GetJobName())
		}
		gpss.Glogger.Infof("stop the following jobs successfully: %s ", strings.Join(successJobs, ", "))
	}
	if len(resp.FailedJobs) > 0 {
		failedJobs := make([]string, 0)
		for _, jobResp := range resp.FailedJobs {
			failedJobs = append(failedJobs, jobResp.GetJobName())
		}
		gpss.Glogger.Infof("stop the following jobs failed: %s ", strings.Join(failedJobs, ", "))
	}
	printResp(resp)
	if len(resp.FailedJobs) > 0 {
		os.Exit(2)
	}
}
