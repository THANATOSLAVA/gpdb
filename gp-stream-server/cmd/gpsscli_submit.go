package cmd

import (
	"context"
	"fmt"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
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
	req := newSubmitReqWithOption()
	var dbconf shared.GreenplumConnection
	var schema string
	if config.Kafka != nil {
		kconf, err := getKafkaConfig(config.Kafka)
		if err != nil {
			return nil, err
		}
		dbconf = config.Kafka.DBConnection
		schema = config.Kafka.Metadata.Schema
		req.Config = &jobapi.JobConfig{
			Kafka: kconf,
		}
	} else if config.File != nil {
		fconf, err := getFileConfig(config)
		if err != nil {
			return nil, err
		}
		req.Config = &jobapi.JobConfig{
			File: fconf,
		}
		dbconf = config.File.DBConnection
		schema = config.File.Metadata.Schema
	} else {
		err = errors.New("invalid config")
	}
	setTarget(req, dbconf)
	setMetadata(req, schema)
	setSchedule(req, config.Schedule)
	return req, err
}

// This function is an intermidiate step to initialize a SubmitJobRequest using
// flags from command line to set the JobOption inside
func newSubmitReqWithOption() *jobapi.SubmitJobRequest {
	jobOption := &jobapi.JobOption{
		Name:  jobName,
		Force: force,
	}
	return &jobapi.SubmitJobRequest{
		Option: jobOption,
	}
}

func setTarget(req *jobapi.SubmitJobRequest, dbconf shared.GreenplumConnection) {
	targetDB := getPbTargetUnitByDBConf(dbconf)
	req.Target = &jobapi.Target{Unit: targetDB}
}

func setMetadata(req *jobapi.SubmitJobRequest, schema string) {
	req.Option.Metadata = &jobapi.MetadataConfig{Schema: schema}
}

func setSchedule(req *jobapi.SubmitJobRequest, schedule *shared.ConfigSchedule) {
	if schedule.MaxRetries != 0 {
		req.Option.Schedule = &jobapi.JobSchedule{
			RetryInterval: schedule.RetryInterval,
			MaxRetries:    int32(schedule.MaxRetries),
		}
	}
}

func getPbTargetUnitByDBConf(dbconf shared.GreenplumConnection) *jobapi.Target_Gpdb {
	targetDB := &jobapi.Target_Gpdb{
		Gpdb: &jobapi.Greenplum{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int32(dbconf.Port),
		},
	}
	return targetDB
}
