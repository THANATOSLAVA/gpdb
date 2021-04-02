package cmd

import (
	"context"
	"os"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
)

var (
	removeAll bool
)

var removeCmd = &cobra.Command{
	Use:   "remove [job name | job ID]",
	Short: "Remove job from stream server",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !removeAll {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		var resp *jobapi.RemoveJobResponse
		if removeAll {
			req := &jobapi.RemoveAllJobRequest{}
			var err error
			resp, err = client.RemoveAllJobs(context.Background(), req)
			if err != nil {
				checkRPCError(err, "RPC error on removing all jobs")
			}
		} else {
			resp = &jobapi.RemoveJobResponse{
				SuccessJobs: make([]*jobapi.JobResponse, 0, len(args)),
				FailedJobs:  make([]*jobapi.JobResponse, 0, len(args)),
			}
			for _, identifier := range args {
				req := &jobapi.RemoveJobRequest{}
				req.JobIdentifier = newJobIdentifierByName(identifier)
				singleJobResp, err := client.RemoveJob(context.Background(), req)
				if err != nil {
					gpss.Glogger.Infof("Error removing %s: %v", identifier, err)
					resp.FailedJobs = append(resp.FailedJobs, &jobapi.JobResponse{JobName: identifier, FailedReason: err.Error()})
				} else {
					if len(singleJobResp.SuccessJobs) == 1 {
						resp.SuccessJobs = append(resp.SuccessJobs, singleJobResp.SuccessJobs[0])
					} else if len(singleJobResp.FailedJobs) == 1 {
						resp.FailedJobs = append(resp.FailedJobs, singleJobResp.FailedJobs[0])
					} else {
						gpss.Glogger.Infof("Error removing %s: %v", identifier, err)
					}
				}
			}
		}
		printResp(resp)
		// when there is job failed, return exist code: 2
		if len(resp.FailedJobs) > 0 {
			os.Exit(internalError)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(removeCmd)
	removeCmd.PersistentFlags().BoolVar(&removeAll, FlagNameAll.String(), false, "remove all jobs")
}
