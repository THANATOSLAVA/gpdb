package cmd

import (
	"fmt"
	"sync"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	// the code is duplicated with cli progress
	withParRawHeaderLineFormat = "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset\tMsgSize"
	noParHeaderLineFormat      = "StartTime\t\t\tEndTime\t\t\t\tMsgNum\t\tMsgSize\t\tInsertedRecords\tRejectedRecords"
	withParDataLineFormat      = "%-5v\t\t%v\t%v\t%-12v\t%-12v\t%-15v"
	noParDataLineFormat        = "%v\t%v\t%-10v\t%-15v\t%-10v\t%-10v"
)

var (
	progressCmdFlagsInit sync.Once
	enablePartition      bool
)

// progressCmd represents the progress command
var progressCmd = &cobra.Command{
	Use:   "progress",
	Short: "A brief description of your command",
	Long: `A longer description that spans multiple lines and likely contains examples
and usage of using your command. For example:

Cobra is a CLI library for Go that empowers applications.
This application is a tool to generate the needed files
to quickly create a Cobra application.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("progress called")
		// TODO move cli here

		// printProgress()
		// printStatus()
	},
}

func init() {
	gpsscliCmd.AddCommand(progressCmd)

}

func printProgress(jp *api.GetCurrentProgressResponse) {
	if enablePartition {
		printProgressByPartition(jp)
	} else {
		printProgressStatistics(jp)
	}
}

// TODO(the function content is dumplicated with cli progress)
func printProgressByPartition(jp *api.GetCurrentProgressResponse) {
	fmt.Println(withParRawHeaderLineFormat)
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			s := fmt.Sprintf(withParDataLineFormat, partition.Record.PartitionId,
				ptypes.TimestampString(partition.Record.StartTime), ptypes.TimestampString(partition.Record.EndTime),
				partition.Record.BeginOffset, partition.Record.EndOffset, partition.MsgSize)
			fmt.Println(s)
			gplog.Debug(s)
		}
	}

}

// TODO(the function content is dumplicated with cli progress)
func printProgressStatistics(jp *api.GetCurrentProgressResponse) {
	fmt.Println(noParHeaderLineFormat)
	var totalMsgNum, totalMsgSize int64
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			totalMsgNum += partition.Record.EndOffset - partition.Record.BeginOffset
			totalMsgSize += partition.MsgSize
		}
	}
	firstPartition := jp.PartitionRecords[0]
	lastPartition := jp.PartitionRecords[len(jp.PartitionRecords)-1]
	if firstPartition != nil && lastPartition != nil {
		s := fmt.Sprintf(noParDataLineFormat, ptypes.TimestampString(firstPartition.Record.StartTime),
			ptypes.TimestampString(lastPartition.Record.EndTime),
			totalMsgNum, totalMsgSize,
			jp.InsertedRecordNum, jp.RejectedRecordNum)
		fmt.Println(s)
		gplog.Debug(s)
	}

}

func initProgressCmdFlags() {
	progressCmdFlagsInit.Do(func() {
		progressCmd.PersistentFlags().BoolVar(&enablePartition, FlagNamePartition.String(), false, "display progress info by partition")
	})
}

func getProgressCmdFlags() *pflag.FlagSet {
	initProgressCmdFlags()
	return progressCmd.PersistentFlags()
}
