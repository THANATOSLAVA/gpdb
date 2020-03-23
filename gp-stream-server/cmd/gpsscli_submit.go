package cmd

import (
	"context"
	"fmt"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	submitCmdFlagsInit sync.Once
	jobName            string
	jobIDOnly          bool
	force              bool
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
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		conn, err := grpcDial()
		gplog.FatalOnError(err)
		client := jobapi.NewJobServiceClient(conn)

		req, err := newSubmitReq(args[0])
		gplog.FatalOnError(err)
		res, err := client.SubmitJob(context.Background(), req)
		gplog.FatalOnError(err)
		if jobIDOnly {
			// need to print the prefix here? "JobID: "
			fmt.Printf("%s", res.JobId)
		} else {
			if res.Message != "" {
				gplog.Info(MessageJobIDPrefix+"%v, %v", res.JobId, res.Message)
			} else {
				gplog.Info(MessageJobIDPrefix+"%v", res.JobId)
			}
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
		submitCmd.PersistentFlags().MarkHidden(FlagNameJobIDOnly.String())
		submitCmd.PersistentFlags().BoolVarP(&force, FlagNameForce.String(), "f", false, "force load config when submitting a job which is already running")
	})
}

func newSubmitReq(conFile string) (*jobapi.SubmitJobRequest, error) {
	config, err := jobconfig.ParseConfig(conFile)
	if err != nil {
		return nil, err
	}
	req := &jobapi.SubmitJobRequest{
		Name:    jobName,
		Options: &jobapi.SubmitOptions{Force: force},
	}
	if config.Kafka != nil {
		kconf, err := GetKafkaConfig(config.Kafka)
		if err != nil {
			return nil, err
		}
		req.Config = &jobapi.JobConfig{
			Kafka: kconf,
		}
	} else if config.File != nil {
		fconf, err := GetFileConfig(config.File)
		if err != nil {
			return nil, err
		}
		req.Config = &jobapi.JobConfig{
			File: fconf,
		}
	} else {
		err = errors.New("invalid config")
	}

	if config.Schedule.MaxRetries != 0 {
		req.Schedule = &jobapi.JobSchedule{
			RetryInterval: config.Schedule.RetryInterval,
			MaxRetries:    int32(config.Schedule.MaxRetries),
		}
	}

	return req, err
}
