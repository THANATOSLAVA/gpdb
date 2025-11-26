package cli

import (
	"bytes"
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"io"
	"os"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v2"
)

var (
	dryRunCmdFlagsInit  sync.Once
	dryRunProperties    map[string]string
	dryRunJobName       string
	includeErrorProcess bool
)

type DryRunObject struct {
	JobID   string `yaml:"jobid"`
	JobName string `yaml:"jobname"`
	JobType string `yaml:"jobtype"`
	Result  string `yaml:"result"`
}

func (d *DryRunObject) ToString() string {
	buffer := bytes.Buffer{}
	buffer.WriteString(fmt.Sprintf("jobid: %s\n", d.JobID))
	buffer.WriteString(fmt.Sprintf("jobname: %s\n", d.JobName))
	buffer.WriteString(fmt.Sprintf("jobtype: %s\n", d.JobType))
	buffer.WriteString(d.Result + "\n")
	return buffer.String()
}

var dryrunCtx = context.Background()

// dryrunCmd represents the desc command
var dryrunCmd = &cobra.Command{
	Use:   "dryrun",
	Short: "dryrun a job by yaml file",
	Long: `Prepare a batch of Kafka messages for the external table without doing the any insert operation.
Then print SQLs that gpss will run.
It is useful if user need to diagnose a failed job.`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfConfigFile
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		filepath := args[0]
		var err error

		name := DetermineJobName(filepath, dryRunJobName)
		req, err := parse.OmniParseToDryRunRequest(filepath, dryRunProperties)
		cmdcommon.CheckErrAndLogExit(err, "cli newDryRunReq failed")
		req.JobName = name
		req.IncludeErrorProcess = includeErrorProcess

		//connect to gpss
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		stream, err := client.Dryrun(dryrunCtx, req)
		cmdcommon.CheckErrAndLogExit(err, "get stream from server failed")
		var resp *api.DryrunResponse
		for {
			resp, err = stream.Recv()
			if io.EOF == err {
				// done
				err = nil
				break
			}
			if nil != err {
				// there is error returned
				gpss.Glogger.Errorf("got error from Dryrun RPC: %v", err)
				break
			}
			data := &DryRunObject{}
			err = yaml.Unmarshal([]byte(resp.GetDescription()), data)
			if err != nil {
				gpss.Glogger.Errorf("parse RPC response failed: %v", err)
				break
			}
			fmt.Println(data.ToString())
		}
		if nil != err {
			os.Exit(cmdcommon.InternalError)
		}
	},
}

func init() {
	dryRunCmdFlagsInit.Do(func() {
		dryrunCmd.PersistentFlags().BoolVar(&includeErrorProcess, cmdcommon.FlagNameIncludeErrorProcess.String(), false, "include error handling process in dryrun command")
		dryrunCmd.PersistentFlags().StringToStringVarP(&dryRunProperties, cmdcommon.FlagNameProperty.String(), "p", map[string]string{}, "Specify a value to set for a property in the config file(default [])")
		dryrunCmd.PersistentFlags().StringVar(&dryRunJobName, cmdcommon.FlagNameJobName.String(), "", "job's name")
	})
	gpsscliCmd.AddCommand(dryrunCmd)
}
