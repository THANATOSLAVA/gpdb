package cli

import (
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"sync"

	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

var (
	listAll             bool
	listJobCmdFlagsInit sync.Once
)

var listJobCmd = &cobra.Command{
	Use:     "job",
	Aliases: []string{"jobs"},
	Short:   "List gpss jobs and status",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return errListInvalidArgs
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
		cmdcommon.CheckErrAndLogExit(err, "list job failed")
		header := fmt.Sprintf("%-36s %-36s %-16s %-8s %-16s %-16s %-32s %-16s %-8s", "JobName", "JobID", "GPHost",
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
			cmdcommon.CheckErrAndLogExit(err, msg)

			var (
				host     string
				port     int
				database string
				schema   string
				table    string
				topic    string
				status   string
			)

			// if the job is "foreign source greenplum target" job, then we should have a gpdb target
			if db := v3.GetEffectiveTarget().GetGPDB(); db != nil {
				host = db.Host
				port = db.Port
				database = db.Database
				schema = db.GetFirstSchema()
				table = db.GetFirstTableName()
				topic = v3.GetEffectiveSource().GetTopicOrURL()
			} else {
				// if the job is "greenplum source foreign target" job, then we should have a gpdb source
				db := v3.GetEffectiveSource().Gpdb
				host = db.Host
				port = db.Port
				database = db.Database
				if tables := db.GetTables(); len(tables) > 0 {
					schema = db.GetFirstSchema()
					table = tables[0].GetTableName()
				}
			}
			// TODO: we should uniform a general column name, maybe we should only list id,name,type,status,time
			// and add another cmd such as inspect/describe to show detailed information for different type jobs.
			// this will be designed and implemented later
			status = jobInfo.GetStatus().Code.String()
			if jobInfo.GetStatus().GetCode() == api.JobStatusCode_JOB_RUNNING && jobInfo.GetStatus().GetMsg() != "" {
				status += fmt.Sprintf("(on %s)", jobInfo.GetStatus().GetMsg())
			}
			fmt.Printf("%-36s %-36s %-16s %-8d %-16s %-16s %-32s %-16s %-8s\n",
				jobInfo.Name, jobInfo.Id, host, port, database,
				schema, table, topic, status)
		}
	},
}

func init() {
	listCmd.AddCommand(listJobCmd)
	initListJobCmdFlags()
}

func initListJobCmdFlags() {
	listJobCmdFlagsInit.Do(func() {
		listCmd.PersistentFlags().BoolVar(&listAll, cmdcommon.FlagNameAll.String(), false, "list all jobs")
	})
}
