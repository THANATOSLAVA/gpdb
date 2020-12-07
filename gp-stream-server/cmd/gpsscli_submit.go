package cmd

import (
	"context"
	"fmt"
	"os"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	submitCmdFlagsInit sync.Once
	jobName            string
	jobIDOnly          bool
	force              bool
	properties         map[string]string
)

const (
	//MessageJobIDPrefix is the prefix for job ID.
	MessageJobIDPrefix = "JobID: "
)

// submitCmd represents the submit command
var submitCmd = &cobra.Command{
	Use:   "submit [config file]",
	Short: "Submit a job which loads data from kafka into greenplum",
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
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)

		errMessagesCount := 0
		for _, jobConfigPath := range args {
			jobName = determineJobName(jobConfigPath, jobName)
			res, err := submitJob(jobConfigPath, client)
			if err != nil {
				gpss.Glogger.Errorf("SubmitJob failed, err: %v", err)
				errMessagesCount += 1
				continue
			}
			messageJobNamePrefix := "JobName: "
			if jobIDOnly {
				// need to print the prefix here? "JobID: "
				fmt.Printf("%s", res.JobName)
			} else {
				if res.Message != "" {
					gpss.Glogger.Infof(MessageJobIDPrefix+"%v,"+messageJobNamePrefix+"%v, %v", res.JobId, res.JobName, res.Message)
				} else {
					gpss.Glogger.Infof(MessageJobIDPrefix+"%v,"+messageJobNamePrefix+"%v", res.JobId, res.JobName)
				}
			}
			// reset jobName for next job when submitting multiple jobs at one time
			jobName = ""
		}

		if errMessagesCount > 0 {
			os.Exit(internalError)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(submitCmd)
	initSubmitCmdFlags()
}

func getSubmitCmdFlags() *pflag.FlagSet {
	initSubmitCmdFlags()
	return submitCmd.PersistentFlags()
}

// GetSubmitCmdFlagNames returns the flag names of submit command.
func GetSubmitCmdFlagNames() map[string]bool {
	return getCmdFlagNames(submitCmd, initSubmitCmdFlags)
}

func initSubmitCmdFlags() {
	submitCmdFlagsInit.Do(func() {
		submitCmd.PersistentFlags().StringVar(&jobName, FlagNameJobName.String(), "", "job's name")
		submitCmd.PersistentFlags().BoolVar(&jobIDOnly, FlagNameJobIDOnly.String(), false, "Only print job ID on success")
		_ = submitCmd.PersistentFlags().MarkHidden(FlagNameJobIDOnly.String())
		submitCmd.PersistentFlags().BoolVarP(&force, FlagNameForce.String(), "f", false, "force load config when submitting a job which is already running")
		submitCmd.PersistentFlags().StringToStringVarP(&properties, FlagNameProperty.String(), "p", map[string]string{}, "Specify a value to set for a property in the config file")
	})
}

func trySubmit(conFile string, client jobapi.JobServiceClient) (res *jobapi.SubmitJobResponse, err error) {
	req, err := parse.OmniParseToSubmitRawRequest(conFile, properties)
	checkErrAndLogExit(err, "cli newSubmitReq failed")
	req.JobName = jobName
	res, err = client.SubmitRawJob(context.Background(), req)
	return
}

func submitJob(conFile string, client jobapi.JobServiceClient) (res *jobapi.SubmitJobResponse, err error) {
	res, err = trySubmit(conFile, client)
	// call stop and remove the conflicting job if ConflictRunningJobName is not empty and force is true
	// and then submit the job again
	if err != nil {
		// not in force mode, return directly
		if !force {
			return
		}
		conflictRunningJobID, ok := common.GetConflictingJobID(err.Error())
		// if err msg doesn't contain conflicting running job id , return the err directly
		if !ok {
			return
		}
		//a lot of test cases check this error message
		gpss.Glogger.Infof(MessageJobIDPrefix+"A job %s with same config is already running", conflictRunningJobID)
		//stop job
		stopJobReq := &jobapi.StopJobRequest{}
		stopJobReq.JobIdentifier = newJobIdentifierByID(conflictRunningJobID)
		_, err = client.StopJob(context.Background(), stopJobReq)
		checkErrAndLogExit(err, "StopJob failed")
		gpss.Glogger.Infof("Stop job %s successfully", conflictRunningJobID)
		//remove job
		removeJobReq := &jobapi.RemoveJobRequest{}
		removeJobReq.JobIdentifier = newJobIdentifierByID(conflictRunningJobID)
		_, err = client.RemoveJob(context.Background(), removeJobReq)
		checkErrAndLogExit(err, "RemoveJob failed")
		gpss.Glogger.Infof(MessageJobIDPrefix+"Remove job %s successfully", conflictRunningJobID)
		//try to submit the job again
		res, err = trySubmit(conFile, client)
	}
	return
}
