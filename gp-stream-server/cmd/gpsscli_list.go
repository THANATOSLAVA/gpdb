package cmd

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

var (
	listAll          bool
	listCmdFlagsInit sync.Once
)

var errListinvalidArgs = errors.New("Invalid args for list command")

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List gpss jobs and status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errListinvalidArgs
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()

		conn, err := grpcDial(gpssHost, gpssPort)
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		req := &api.ListJobRequest{
			ListAll: listAll,
		}
		res, err := client.ListJobs(context.Background(), req)
		gplog.FatalOnError(err)
		header := fmt.Sprintf("%-36s%-16s%-8s%-16s%-16s%-32s%-16s%-8s", "JobID", "GPHost",
			"GPPort", "DataBase", "Schema", "Table", "Topic", "Status")
		fmt.Println(header)
		for _, jobInfo := range res.JobInfos {
			fmt.Printf("%-36s%-16s%-8d%-16s%-16s%-32s%-16s%-8s\n",
				jobInfo.Id, jobInfo.Host, jobInfo.Port, jobInfo.Database,
				jobInfo.Schema, jobInfo.Table, jobInfo.Topic, jobInfo.GetStatus().Code)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(listCmd)
	initListCmdFlags()
}

func initListCmdFlags() {
	listCmdFlagsInit.Do(func() {
		listCmd.PersistentFlags().BoolVar(&listAll, FlagNameAll.String(), false, "list all jobs")
	})
}
