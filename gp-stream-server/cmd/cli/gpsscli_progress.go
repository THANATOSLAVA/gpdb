package cli

import (
	"context"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"io"
	"sync"
	"time"

	//nolint:staticcheck
	"github.com/golang/protobuf/ptypes"
	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	NoParHeaderLineFormat = "StartTime\t\t\tEndTime\t\t\tMsgNum\t\tMsgSize\t\tInsertedRecords\tRejectedRecords\tSpeed"
	noParDataLineFormat   = "%v\t%v\t\t%-10v\t%-15v\t%-10v\t%-10v\t%v/sec"

	WithParHeaderLineFormat = "PartitionID\tStartTime\t\t\tEndTime\t\t\t\tBeginOffset\tEndOffset\tMsgSize\t\tSpeed"
	withParDataLineFormat   = "%-5v\t\t%v\t\t%v\t\t%-12v\t%-12v\t%-15v\t%v/sec"
)

var (
	progressCmdFlagsInit sync.Once
	EnablePartition      bool
	scrolling            bool
)

// progressCmd represents the progress command
var progressCmd = &cobra.Command{
	Use:   "progress [job name | job ID]",
	Short: "progress loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		identifier := args[0]
		_, err := getProgress(identifier, client, EnablePartition)
		cmdcommon.CheckErrAndLogExit(err, "failed to get progress information")
	},
}

func printAndLog(msg string) {
	// why fmt and log here?
	fmt.Println(msg)
	gpss.Glogger.Debugf(msg)
}

func init() {
	gpsscliCmd.AddCommand(progressCmd)
}

func getProgress(identifier string, client api.JobServiceClient, EnablePartition bool) (*api.JobStatus, error) {
	req := &api.GetCurrentProgressRequest{}
	req.JobIdentifier = NewJobIdentifierByName(identifier)
	resp, err := client.GetCurrentProgress(context.Background(), req)
	if err != nil {
		return nil, fmt.Errorf("get progress failed, reason: %v", err)
	}

	// if mode is scrolling, we only print header once
	if scrolling {
		printHeader()
	}

	for {
		jp, err := resp.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("progress recv failed, reason: %v", err)
		}
		// if not scrolling mode, we should clear the terminal screen first and print header in every loop
		if !scrolling {
			// Clear the terminal screen
			fmt.Print("\033[H\033[2J")
			printHeader()
		}
		PrintProgress(jp)
	}
	statusResp, err := waitJob(identifier, client)
	if err != nil {
		return nil, fmt.Errorf("wait job failed, reason: %v\n", err)
	}
	status := statusResp.Status
	//nolint:staticcheck
	t, _ := ptypes.Timestamp(status.Time)

	var msg string
	if status.Code == api.JobStatusCode_JOB_STOPPED {
		msg = fmt.Sprintf("Job %v stopped normally at %v ", identifier, t)
	} else {
		msg = fmt.Sprintf("Job %v stopped with error at %v, reason: %v", identifier, t, status.Msg)
	}
	printAndLog(msg)
	return status, nil
}

func printHeader() {
	if EnablePartition {
		fmt.Println(WithParHeaderLineFormat)
	} else {
		fmt.Println(NoParHeaderLineFormat)
	}
}

func PrintProgress(jp *api.GetCurrentProgressResponse) {
	if EnablePartition {
		PrintProgressByPartition(jp)
	} else {
		PrintProgressStatistics(jp)
	}
}

func PrintProgressByPartition(jp *api.GetCurrentProgressResponse) {
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			var transferSpeed float64
			var interval int64

			//nolint:staticcheck
			startTime, e1 := time.Parse(time.RFC3339, ptypes.TimestampString(partition.Record.StartTime))
			//nolint:staticcheck
			endTime, e2 := time.Parse(time.RFC3339, ptypes.TimestampString(partition.Record.EndTime))
			if e1 == nil && e2 == nil {
				interval = endTime.Sub(startTime).Nanoseconds()
			}
			if interval > 0 {
				transferSpeed = float64(partition.MsgSize) / float64(interval) * 1e9
			}
			displaySpeed := util.ByteFormat(transferSpeed).String()
			s := fmt.Sprintf(withParDataLineFormat, partition.Record.PartitionId,
				startTime.Format(gpss.DateTimeStampFormat), endTime.Format(gpss.DateTimeStampFormat),
				partition.Record.BeginOffset, partition.Record.EndOffset, partition.MsgSize, displaySpeed)
			printAndLog(s)
		}
	}
}

func PrintProgressStatistics(jp *api.GetCurrentProgressResponse) {
	// For stopped rabbitmq jobs, client will recieve several empty records.
	// We should ignore them to avoid panic errors in following codes.
	if len(jp.PartitionRecords) == 0 {
		return
	}

	var totalMsgNum, totalMsgSize int64
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			totalMsgNum += partition.MsgNum
			totalMsgSize += partition.MsgSize
		}
	}
	firstPartition := jp.PartitionRecords[0]
	lastPartition := jp.PartitionRecords[len(jp.PartitionRecords)-1]
	if firstPartition != nil && lastPartition != nil {
		var transferSpeed float64
		var interval int64

		//nolint:staticcheck
		startTime, e1 := time.Parse(time.RFC3339, ptypes.TimestampString(firstPartition.Record.StartTime))
		//nolint:staticcheck
		endTime, e2 := time.Parse(time.RFC3339, ptypes.TimestampString(lastPartition.Record.EndTime))
		if e1 == nil && e2 == nil {
			interval = endTime.Sub(startTime).Nanoseconds()
		}
		if interval > 0 {
			transferSpeed = float64(totalMsgSize) / float64(interval) * 1e9
		}
		displaySpeed := util.ByteFormat(transferSpeed).String()
		s := fmt.Sprintf(noParDataLineFormat, startTime.Format(gpss.DateTimeStampFormat),
			endTime.Format(gpss.DateTimeStampFormat),
			totalMsgNum, totalMsgSize,
			jp.InsertedRecordNum, jp.RejectedRecordNum, displaySpeed)
		printAndLog(s)
	}
}

func initProgressCmdFlags() {
	progressCmdFlagsInit.Do(func() {
		progressCmd.PersistentFlags().BoolVar(&EnablePartition, cmdcommon.FlagNamePartition.String(), false, "display progress info by partition")
		progressCmd.PersistentFlags().BoolVar(&scrolling, cmdcommon.FlagNameScrolling.String(), false, "display progress with scrolling mode")
	})
}

func GetProgressCmdFlags() *pflag.FlagSet {
	initProgressCmdFlags()
	return progressCmd.PersistentFlags()
}
