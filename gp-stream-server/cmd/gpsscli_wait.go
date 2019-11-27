package cmd

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

var (
	errLackOfJobID = errors.New("wait command needs a job ID")
)

// waitCmd represents the wait command
var waitCmd = &cobra.Command{
	Use:   "wait <jobID>",
	Short: "Wait a gpss job until stop",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		// TODO move cli here
	},
}

func handleWaitJobResponse(id string, rsp *api.JobStatus) {
	gplog.Debug("Wait a job: %v, status %v", id, rsp.Code)
	if rsp.Msg != "" {
		gplog.FatalOnError(errors.Errorf("Wait job errMsg: %s", rsp.Msg))
	}
}

func init() {
	gpsscliCmd.AddCommand(waitCmd)
}
