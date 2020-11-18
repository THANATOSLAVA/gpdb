package cmd

import (
	"context"
	"errors"
	"fmt"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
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
		client := jobapi.NewJobServiceClient(conn)
		//List all jobs or running jobs, set JobIdentifiers to be nil
		req := &jobapi.ListJobRequest{}
		res, err := client.ListJobs(context.Background(), req)
		checkErrAndLogExit(err, "list job failed")
		header := fmt.Sprintf("%-36s%-36s%-16s%-8s%-16s%-16s%-32s%-16s%-8s", "JobName", "JobID", "GPHost",
			"GPPort", "DataBase", "Schema", "Table", "Topic", "Status")
		fmt.Println(header)
		for _, jobInfo := range res.JobInfos {
			//if not list all jobs and job status is not running, skip
			if !listAll && jobInfo.Status.Code != jobapi.JobStatusCode_JOB_RUNNING {
				continue
			}
			t := common.GetTatgetFromPBJobInfo(jobInfo)
			if nil == t {
				gpss.Glogger.Warnf("job name: %s, jobinfo target is empty", jobInfo.Name)
				continue
			}
			topicOrURL := common.GetTopicOrURLFromJobInfo(jobInfo)
			// TODO: we should uniform a general column name
			// "topic" is only for kafka, not the job
			fmt.Printf("%-36s%-36s%-16s%-8d%-16s%-16s%-32s%-16s%-8s\n",
				jobInfo.Name, jobInfo.Id, t.Host, t.Port, t.Database,
				t.Schema, t.Table, topicOrURL, jobInfo.GetStatus().Code)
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

func listJobByName(name string, client jobapi.JobServiceClient) (j *jobapi.JobInfo, ok bool) {
	jobIdentifier := newJobIdentifierByName(name)
	req := &jobapi.ListJobRequest{JobIdentifiers: []*jobapi.JobIdentifier{jobIdentifier}}
	res, err := client.ListJobs(context.Background(), req)
	checkErrAndLogExit(err, "list job by nama failed")
	if res.JobInfos == nil || len(res.JobInfos) < 1 {
		return
	}
	jobInfo := res.JobInfos[0]
	if jobInfo.Name != name {
		return
	}
	j = jobInfo
	ok = true
	return
}
