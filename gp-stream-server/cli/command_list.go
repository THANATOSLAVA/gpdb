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

var listAll bool
var ListCmd = &cobra.Command{
	Use:   "list",
	Short: "List gpss jobs and status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errors.New("Invalid args for list command")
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
		req := &api.ListJobRequest{
			ListAll: listAll,
		}
		jobInfoList, err := client.ListJobs(context.Background(), req)
		gplog.FatalOnError(err)
		header := fmt.Sprintf("%-36s%-16s%-8s%-16s%-16s%-32s%-16s%-8s", "JobID", "GPHost",
			"GPPort", "DataBase", "Schema", "Table", "Topic", "Status")
		fmt.Println(header)
		for _, jobInfo := range jobInfoList.JobList {
			fmt.Printf("%-36s%-16s%-8d%-16s%-16s%-32s%-16s%-8s\n",
				jobInfo.ID, jobInfo.Host, jobInfo.Port, jobInfo.Database,
				jobInfo.Schema, jobInfo.Table, jobInfo.Topic, jobInfo.GetStatus().Code)
		}
	},
}

func init() {
	ListCmd.PersistentFlags().BoolVar(&listAll, "all", false, "list all jobs")
}
