package cli

import (
	"context"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

var (
	removeAll   bool
	removeForce bool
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
		client := api.NewJobServiceClient(conn)
		pclient := api.NewPublicClient(conn)
		var resp *api.RemoveJobResponse
		if removeAll {
			var err error
			resp, err = ForceRemoveAllJobs(client)
			if err != nil {
				checkRPCError(err, "RPC error on removing all jobs")
			}
		} else {
			resp = &api.RemoveJobResponse{
				SuccessJobs: make([]*api.JobResponse, 0, len(args)),
				FailedJobs:  make([]*api.JobResponse, 0, len(args)),
			}
			for _, identifier := range args {
				singleJobResp, err := removeJobForce(pclient, identifier)
				if err != nil {
					gpss.Glogger.Infof("Error removing %s: %v", identifier, err)
					resp.FailedJobs = append(resp.FailedJobs, &api.JobResponse{JobName: identifier, FailedReason: err.Error()})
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
			os.Exit(cmdcommon.InternalError)
		}
	},
}

func removeJobForce(client api.PublicClient, identifier string) (res *api.RemoveJobResponse, err error) {
	//stop job
	if removeForce {
		stopJobReq := &api.StopJobRequest{}
		stopJobReq.JobIdentifier = NewJobIdentifierByName(identifier)
		stopResp, err := client.StopJob(context.Background(), stopJobReq)
		cmdcommon.CheckErrAndLogExit(err, "StopJob failed")
		if err != nil {
			printResp(stopResp)
			return nil, err
		}
		gpss.Glogger.Infof("Stop job %s successfully", identifier)
	}
	//remove job
	removeJobReq := &api.RemoveJobRequest{}
	removeJobReq.JobIdentifier = NewJobIdentifierByName(identifier)
	resp, err := client.RemoveJob(context.Background(), removeJobReq)
	if err == nil {
		gpss.Glogger.Infof("Remove job %s successfully", identifier)
	}
	return resp, err
}

func ForceRemoveAllJobs(client api.JobServiceClient) (resp *api.RemoveJobResponse, err error) {
	//stop all the jobs
	if removeForce {
		stopJobReq := &api.StopAllJobRequest{}
		stopJobResp, err := client.StopAllJobs(context.Background(), stopJobReq)
		cmdcommon.CheckErrAndLogExit(err, "RPC error on stoping all the jobs.")
		if err != nil {
			printResp(stopJobResp)
			return nil, err
		}
		gpss.Glogger.Infof("Stop all jobs successfully")
	}
	//remove all the jobs
	req := &api.RemoveAllJobRequest{}
	resp, err = client.RemoveAllJobs(context.Background(), req)
	if err == nil {
		gpss.Glogger.Infof("Remove all the jobs %s successfully")
	}
	return resp, err
}

func init() {
	gpsscliCmd.AddCommand(removeCmd)
	removeCmd.PersistentFlags().BoolVar(&removeAll, cmdcommon.FlagNameAll.String(), false, "remove all jobs")
	removeCmd.PersistentFlags().BoolVarP(&removeForce, cmdcommon.FlagNameForce.String(), "f", false, "stop and remove job by job name/id")
}
