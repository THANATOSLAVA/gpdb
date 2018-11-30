package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

var jobName string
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
		if verbose {
			gplog.SetVerbosity(gplog.LOGDEBUG)
		}
		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)

		req := &api.SubmitJobRequest{
			Config: GetConfig(args[0]),
			Name:   jobName,
		}
		job, err := client.SubmitJob(context.Background(), req)
		gplog.FatalOnError(err)
		if jobIDOnly {
			fmt.Printf("%s", job.ID)
		} else {
			gplog.Info("JobID: %v", job.ID)
		}
	},
}

func init() {
	SubmitCmd.PersistentFlags().StringVar(&jobName, "name", "", "job's name")
	SubmitCmd.PersistentFlags().BoolVar(&jobIDOnly, "id-only", false, "Only print job ID on success")
}
