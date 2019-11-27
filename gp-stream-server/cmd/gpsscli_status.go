package cmd

import (
	"fmt"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
)

// statusCmd represents the status command
var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("status called")
	},
}

func init() {
	gpsscliCmd.AddCommand(statusCmd)

}

func printStatus(jobID string, status *api.JobStatus) {
	msg := fmt.Sprintf("Job %s, status %v, errmsg [%s], time %v", jobID,
		status.GetCode(), status.GetMsg(), ptypes.TimestampString(status.GetTime()))
	fmt.Println(msg)
	gplog.Info(msg)
}
