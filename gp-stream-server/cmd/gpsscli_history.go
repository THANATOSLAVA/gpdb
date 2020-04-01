package cmd

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	// MessageHistoryEmpty is used to remind the user that the history is empty.
	MessageHistoryEmpty = "the history seems empty"
	// MessageHistoryHeader is the header of history command.
	MessageHistoryHeader = "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset"
)

// History mode
const (
	HistoryModeLatest = "latest"
	HistoryModeAll    = "all"
)

var (
	historyCmdFlagsInit sync.Once
	historyMode         string
)

var (
	errLackOfKafkaConfig = errors.New("lack of kafka config")
)

// historyCmd represents the history command
var historyCmd = &cobra.Command{
	Use:   "history [config file]",
	Short: "show gpsscli job loading history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfConfigFile
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		config, err := jobconfig.ParseConfig(args[0])
		checkErrAndLogExit(err, "histoy command parse config failed")
		req, err := common.JobConfig2GetLoadHistoryRequest(config)
		checkErrAndLogExit(err, "histoy command convert to rpc request failed")
		req.Mode = getHistoryModeInt()
		conn, err := grpcDial()
		checkErrAndLogExit(err, "history command dial rpc failed")
		client := jobapi.NewJobServiceClient(conn)
		res, err := client.GetLoadHistory(context.Background(), req)
		if err != nil {
			gplog.Fatal(err, "Get history failed")
		}

		printHistoryHeader()
		for _, record := range res.Records {
			printHistoryRecord(record.PartitionId, ptypes.TimestampString(record.StartTime),
				ptypes.TimestampString(record.EndTime), record.BeginOffset, record.EndOffset)
		}
	},
}

func getHistoryCmdFlags() *pflag.FlagSet {
	initHistoryCmdFlags()
	return historyCmd.PersistentFlags()
}

func initHistoryCmdFlags() {
	historyCmdFlagsInit.Do(func() {
		historyCmd.PersistentFlags().StringVar(&historyMode, FlagNameHistoryMode.String(), "latest",
			"all: print all commit history\nlatest: print commit history of last batch\n")

	})
}

func getHistoryModeInt() (modeInt jobapi.HistoryRequestMode) {
	switch historyMode {
	case HistoryModeLatest:
		modeInt = jobapi.HistoryRequestMode_REQUEST_LATEST
	case HistoryModeAll:
		modeInt = jobapi.HistoryRequestMode_REQUEST_ALL
	default:
		modeInt = jobapi.HistoryRequestMode_REQUEST_DEFAULT
	}
	return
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
