package cmd

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	noParRawHeaderLineFormat = "StartTime\tEndTime\tMsgNum\tMsgSize\tInsertedRecords\tRejectedRecords\tSpeed"
	noParRawDataLineFormat   = noParDataLineFormat
	noParHeaderLineFormat    = "StartTime\t\t\tEndTime\t\t\t\tMsgNum\t\tMsgSize\t\tInsertedRecords\tRejectedRecords\tSpeed"
	noParDataLineFormat      = "%v\t%v\t%-10v\t%-15v\t%-10v\t%-10v\t%v/sec"

	withParRawHeaderLineFormat = "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset\tMsgSize\tSpeed"
	withParRawDataLineFormat   = "%-5v\t%v\t%v\t%-12v\t%-12v\t%-15v\t%v/sec"
	withParHeaderLineFormat    = "PartitionID\tStartTime\t\t\tEndTime\t\t\t\tBeginOffset\tEndOffset\tMsgSize\t\tSpeed"
	withParDataLineFormat      = "%-5v\t\t%v\t%v\t%-12v\t%-12v\t%-15v\t%v/sec"
)

var (
	progressCmdFlagsInit sync.Once
	enablePartition      bool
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
		initGpsscliLogger()
		conn, err := grpcDial()
		if nil != err {
			logAndExit("grpc dial failed, reason: %v\n", err)
		}
		client := jobapi.NewJobServiceClient(conn)
		identifier := args[0]
		getProgress(identifier, client, enablePartition)
	},
}

func printAndLog(msg string) {
	fmt.Println(msg)
	gplog.Debug(msg)
}

func init() {
	gpsscliCmd.AddCommand(progressCmd)
}

func getProgress(identifier string, client jobapi.JobServiceClient, enablePartition bool) *jobapi.JobStatus {
	req := &jobapi.GetCurrentProgressRequest{}
	req.JobIdentifier = getJobIdentifier(identifier, client)
	resp, err := client.GetCurrentProgress(context.Background(), req)
	if nil != err {
		logAndExit("get process failed, reason: %v\n", err)
	}

	if enablePartition {
		fmt.Println(withParHeaderLineFormat)
	} else {
		fmt.Println(noParHeaderLineFormat)
	}

	for {
		jp, err := resp.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			gplog.FatalOnError(err)
		}
		printProgress(jp)
	}

	getJobStatusResponse, err := getJobStatus(identifier, client)
	if nil != err {
		logAndExit("get job status failed, reason: %v\n", err)
	}
	status := getJobStatusResponse.Status
	t, _ := ptypes.Timestamp(status.Time)

	var msg string
	if status.Code == jobapi.JobStatusCode_JOB_STOPPED {
		msg = fmt.Sprintf("Job %v stopped normally at %v ", identifier, t)
	} else {
		msg = fmt.Sprintf("Job %v stopped with error at %v\n%s", identifier, t, status.Msg)
	}
	printAndLog(msg)
	return status
}

func printProgress(jp *jobapi.GetCurrentProgressResponse) {
	if enablePartition {
		printProgressByPartition(jp)
	} else {
		printProgressStatistics(jp)
	}
}

func printProgressByPartition(jp *jobapi.GetCurrentProgressResponse) {
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			var transferSpeed float64 = 0
			var interval int64 = 0

			startTime, e1 := time.Parse(time.RFC3339, ptypes.TimestampString(partition.Record.StartTime))
			endTime, e2 := time.Parse(time.RFC3339, ptypes.TimestampString(partition.Record.EndTime))
			if e1 == nil && e2 == nil {
				interval = endTime.Sub(startTime).Nanoseconds()
			}
			if interval > 0 {
				transferSpeed = float64(partition.MsgSize) / float64(interval) * 1e9
			}
			displaySpeed := util.ByteFormat(transferSpeed).String()
			s := fmt.Sprintf(withParDataLineFormat, partition.Record.PartitionId,
				ptypes.TimestampString(partition.Record.StartTime), ptypes.TimestampString(partition.Record.EndTime),
				partition.Record.BeginOffset, partition.Record.EndOffset, partition.MsgSize, displaySpeed)
			printAndLog(s)
		}
	}
}

func printProgressStatistics(jp *jobapi.GetCurrentProgressResponse) {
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
		var transferSpeed float64 = 0
		var interval int64 = 0

		startTime, e1 := time.Parse(time.RFC3339, ptypes.TimestampString(firstPartition.Record.StartTime))
		endTime, e2 := time.Parse(time.RFC3339, ptypes.TimestampString(lastPartition.Record.EndTime))
		if e1 == nil && e2 == nil {
			interval = endTime.Sub(startTime).Nanoseconds()
		}
		if interval > 0 {
			transferSpeed = float64(totalMsgSize) / float64(interval) * 1e9
		}
		displaySpeed := util.ByteFormat(transferSpeed).String()
		s := fmt.Sprintf(noParDataLineFormat, ptypes.TimestampString(firstPartition.Record.StartTime),
			ptypes.TimestampString(lastPartition.Record.EndTime),
			totalMsgNum, totalMsgSize,
			jp.InsertedRecordNum, jp.RejectedRecordNum, displaySpeed)
		printAndLog(s)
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
