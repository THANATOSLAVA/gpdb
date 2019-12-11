package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var LoadCmd = &cobra.Command{
	Use:   "load [config file]",
	Short: "Load data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()
		//connect to gpss
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		config, err := jobconfig.ParseConfig(args[0])
		gplog.FatalOnError(err)
		submitReq := &api.SubmitJobRequest{
			Name:    jobName,
			Options: &api.SubmitOptions{Force: forceLoad},
		}
		if config.Kafka != nil {
			kconf, err := GetKafkaConfig(config.Kafka)
			gplog.FatalOnError(err)
			submitReq.Config = &api.JobConfig{
				Kafka: kconf,
			}
		} else if config.File != nil {
			fconf, err := GetFileConfig(config.File)
			gplog.FatalOnError(err)
			submitReq.Config = &api.JobConfig{
				File: fconf,
			}
		} else {
			gplog.Fatal(errors.New("invalid config"), "")
		}
		submitRes, err := client.SubmitJob(context.Background(), submitReq)
		gplog.FatalOnError(err)
		jobID := submitRes.JobId
		//start a job
		startReq := &api.StartJobRequest{}
		startReq.QuitAtEof = qeof
		err = setResetFlages(startReq)
		gplog.FatalOnError(err)
		startReq.JobId = jobID
		startReq.NoReuse = noReuse
		startReq.RandomExternalTable = randomExt
		_, err = client.StartJob(context.Background(), startReq)
		gplog.FatalOnError(err)
		status := getProgress(jobID, client, enablePartition)
		if status.Code == api.JobStatusCode_JOB_ERROR {
			client.WaitJob(context.Background(), &api.WaitJobRequest{JobId: jobID})
			os.Exit(1)
		}
	},
}

func init() {
	LoadCmd.PersistentFlags().BoolVar(&qeof, "quit-at-eof", false, "gpkafka load will quit after reading kafka EOF")
	LoadCmd.PersistentFlags().BoolVar(&forceResetEarliest, "force-reset-earliest", false, "gpkafka load will continue to load from earliest available message")
	LoadCmd.PersistentFlags().BoolVar(&forceResetLatest, "force-reset-latest", false, "gpkafka load will continue to load from new messages")
	LoadCmd.PersistentFlags().StringVar(&forceResetTimestamp, "force-reset-timestamp", "", "gpss job will continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format")
	LoadCmd.PersistentFlags().StringVar(&jobName, "name", "", "job's name")
	LoadCmd.PersistentFlags().BoolVar(&noReuse, "no-reuse", false, "gpss job will not reuse the existing external table")
	LoadCmd.PersistentFlags().BoolVar(&randomExt, "random-external-table", false, "gpss job will choose random name for external table and drop it when quit")
	LoadCmd.PersistentFlags().MarkHidden("random-external-table")
	LoadCmd.PersistentFlags().BoolVar(&enablePartition, "partition", false, "display progress info by partition")
	LoadCmd.PersistentFlags().BoolVarP(&forceLoad, "force-load", "f", false, "force load config for running job")
}
