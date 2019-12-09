package cmd

import (
	"errors"
	"fmt"
	"sync"

	"github.com/pivotal/gp-stream-server/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	//gpssHost            = "127.0.0.1"
	startCmdFlagsInit   sync.Once
	qeof                bool
	forceResetEarliest  bool
	forceResetLatest    bool
	forceResetTimestamp string
	noReuse             bool
	randomExt           bool
)

var (
	errMsgTooManyForceResets = errors.New("too many force reset flags")
)

// startCmd represents the start command
var startCmd = &cobra.Command{
	Use:   "start",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("start called")
		// TODO move cli here
	},
}

func init() {
	gpsscliCmd.AddCommand(startCmd)
	initStartCmdFlags()
}

func initStartCmdFlags() {
	startCmdFlagsInit.Do(func() {
		startCmd.PersistentFlags().BoolVar(&qeof, FlagNameQeof.String(), false, "quit after reading kafka EOF")
		startCmd.PersistentFlags().BoolVar(&forceResetEarliest, FlagNameForceResetEarliest.String(), false, "continue to load from earliest available message")
		startCmd.PersistentFlags().BoolVar(&forceResetLatest, FlagNameForceResetLatest.String(), false, "continue to load from new messages")
		startCmd.PersistentFlags().StringVar(&forceResetTimestamp, FlagNameForceResetTimestamp.String(), "", "continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format")
		startCmd.PersistentFlags().BoolVar(&noReuse, FlagNameNoReuse.String(), false, "job will not reuse the existing external table")
		startCmd.PersistentFlags().BoolVar(&randomExt, FlagNameRandomExt.String(), false, "job will choose random name for external table and drop it when quit")
		startCmd.PersistentFlags().MarkHidden(FlagNameRandomExt.String())
	})
}

func getStartCmdFlags() *pflag.FlagSet {
	initStartCmdFlags()
	return startCmd.PersistentFlags()
}

// newStartJobRequestByID return start job request by id(string)
func newStartJobRequestByID(id string) (req *api.StartJobRequest, err error) {
	req = &api.StartJobRequest{}
	req.JobId = id
	err = setStartJobRequestFlages(req)
	return
}

func setStartJobRequestFlages(req *api.StartJobRequest) error {
	req.QuitAtEof = qeof
	return setResetFlages(req)
}

// setResetFlages set force reset flag, if there are more than one force reset flag, an error is return
func setResetFlages(req *api.StartJobRequest) error {
	var forceNum int
	var forceReset = new(api.ForceReset)
	defer func() {
		if forceNum != 1 {
			forceReset = nil
		}
		req.ForceReset = forceReset
	}()
	if forceResetEarliest {
		forceReset.Type = common.JobOffsetTypeFromEarliest
		forceNum++
	}
	if forceResetLatest {
		forceReset.Type = common.JobOffsetTypeFromLatest
		forceNum++
	}
	if forceResetTimestamp != "" {
		forceReset.Type = common.JobOffsetTypeFromTimestamp
		forceReset.Value = forceResetTimestamp
		forceNum++
	}
	if forceNum > 1 {
		return errMsgTooManyForceResets
	}
	return nil
}
