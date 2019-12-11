package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var jobIDOnly bool

var SubmitCmd = &cobra.Command{
	Use:   "submit [config file]",
	Short: "Submit a job which loads data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("A config file is needed")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		config, err := jobconfig.ParseConfig(args[0])
		gplog.FatalOnError(err)
		req := &api.SubmitJobRequest{
			Name:    jobName,
			Options: &api.SubmitOptions{Force: forceLoad},
		}
		if config.Kafka != nil {
			kconf, err := GetKafkaConfig(config.Kafka)
			gplog.FatalOnError(err)
			req.Config = &api.JobConfig{
				Kafka: kconf,
			}
		} else if config.File != nil {
			fconf, err := GetFileConfig(config.File)
			gplog.FatalOnError(err)
			req.Config = &api.JobConfig{
				File: fconf,
			}
			req.Config.File = fconf
		} else {
			gplog.Fatal(errors.New("invalid config"), "")
		}
		res, err := client.SubmitJob(context.Background(), req)
		gplog.FatalOnError(err)
		if jobIDOnly {
			fmt.Printf("%s", res.JobId)
		} else {
			if res.Message != "" {
				gplog.Info("JobID: %v, %v", res.JobId, res.Message)
			} else {
				gplog.Info("JobID: %v", res.JobId)
			}
		}
	},
}

func init() {
	SubmitCmd.PersistentFlags().StringVar(&jobName, "name", "", "job's name")
	SubmitCmd.PersistentFlags().BoolVar(&jobIDOnly, "id-only", false, "Only print job ID on success")
	SubmitCmd.PersistentFlags().MarkHidden("id-only")
	SubmitCmd.PersistentFlags().BoolVarP(&forceLoad, "force-load", "f", false, "force load config when submitting a job which is already running")
}
