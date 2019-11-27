package cmd

import (
	"errors"
	"fmt"
	"sync"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	// MessageHistoryEmpty is used to remind the user that the history is empty.
	MessageHistoryEmpty = "the history seems empty"
	// MessageHistoryHeader is the header of history command.
	MessageHistoryHeader = "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset"
)

var (
	errHistoryLackOfConfigFile = errors.New("History needs one config file")
)

var (
	historyCmdFlagsInit sync.Once
	historyMode         string
)

// historyCmd represents the history command
var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("history called")

		// TODO if len(records) == 0, printHistoryEmpty()
	},
}

func getHistoryModeInt() (modeInt api.HistoryRequestMode) {
	switch historyMode {
	case "latest":
		modeInt = api.HistoryRequestMode_REQUEST_LATEST
	case "all":
		modeInt = api.HistoryRequestMode_REQUEST_ALL
	default:
		modeInt = api.HistoryRequestMode_REQUEST_DEFAULT
	}
	return
}

func getHistoryCmdFlags() *pflag.FlagSet {
	initHistoryCmdFlags()
	return historyCmd.PersistentFlags()
}

func initHistoryCmdFlags() {
	historyCmdFlagsInit.Do(func() {
		historyCmd.PersistentFlags().StringVar(&historyMode, "show-commit-history", "latest",
			"all: print all commit history\nlatest: print commit history of last batch\n")

	})
}

func printHistoryHeader() {
	fmt.Println(MessageHistoryHeader)
}

func printHistoryEmpty() {
	fmt.Println(MessageHistoryEmpty)
}

func printHistoryRecord(partitionID int32, start, end string, from, to int64) {
	fmt.Printf("%v\t%v\t%v\t%v\t%v\n", partitionID, start, end, from, to)
}

func init() {
	gpsscliCmd.AddCommand(historyCmd)
	initHistoryCmdFlags()
}
