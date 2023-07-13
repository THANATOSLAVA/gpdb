package cmd

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/parse"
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
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		//List all jobs or running jobs, set JobIdentifiers to be nil
		req := &api.ListJobRequest{}
		res, err := client.ListJobs(context.Background(), req)
		checkErrAndLogExit(err, "list job failed")
		header := fmt.Sprintf("%-36s%-36s%-16s%-8s%-16s%-16s%-32s%-16s%-8s", "JobName", "JobID", "GPHost",
			"GPPort", "DataBase", "Schema", "Table", "Topic", "Status")
		fmt.Println(header)
		for _, jobInfo := range res.JobInfos {
			//if not list all jobs and job status is not running, skip
			if !listAll && jobInfo.Status.Code != api.JobStatusCode_JOB_RUNNING {
				continue
			}
			// use yaml directly
			yaml := jobInfo.YamlContent
			v3, err := parse.OmniParseToV3([]byte(yaml))
			msg := fmt.Sprintf("parse job: %v yaml failed", jobInfo.Name)
			checkErrAndLogExit(err, msg)
			t := v3.GetEffectiveTarget().Gpdb
			topicOrURL := v3.GetEffectiveSource().GetTopicOrURL()
			// TODO: we should uniform a general column name
			// "topic" is only for kafka, not the job
			fmt.Printf("%-36s%-36s%-16s%-8d%-16s%-16s%-32s%-16s%-8s\n",
				jobInfo.Name, jobInfo.Id, t.Host, t.Port, t.Database,
				t.GetFirstSchema(), t.GetFirstTableName(), topicOrURL, jobInfo.GetStatus().Code)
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
