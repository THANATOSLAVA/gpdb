package cmd

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	noParRawHeaderLineFormat = "StartTime\tEndTime\tMsgNum\tMsgSize\tInsertedRecords\tRejectedRecords"
	noParRawDataLineFormat   = noParDataLineFormat
	noParHeaderLineFormat    = "StartTime\t\t\tEndTime\t\t\t\tMsgNum\t\tMsgSize\t\tInsertedRecords\tRejectedRecords"
	noParDataLineFormat      = "%v\t%v\t%-10v\t%-15v\t%-10v\t%-10v"

	withParRawHeaderLineFormat = "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset\tMsgSize"
	withParRawDataLineFormat   = "%-5v\t%v\t%v\t%-12v\t%-12v\t%-15v"
	withParHeaderLineFormat    = "PartitionID\tStartTime\t\t\tEndTime\t\t\t\tBeginOffset\tEndOffset\tMsgSize"
	withParDataLineFormat      = "%-5v\t\t%v\t%v\t%-12v\t%-12v\t%-15v"
)

var (
	progressCmdFlagsInit sync.Once
	enablePartition      bool
)

// progressCmd represents the progress command
var progressCmd = &cobra.Command{
	Use:   "progress [job ID]",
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
		client := api.NewGpkafkaClient(conn)
		jobID := args[0]
		getProgress(jobID, client, enablePartition)
	},
}

func printAndLog(msg string) {
	fmt.Println(msg)
	gplog.Debug(msg)
}

func init() {
	gpsscliCmd.AddCommand(progressCmd)
}

func getProgress(jobID string, client api.GpkafkaClient, enablePartition bool) *api.JobStatus {
	resp, err := client.GetCurrentProgress(context.Background(), &api.GetCurrentProgressRequest{JobId: jobID})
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

	getJobStatusResponse, err := client.GetJobStatus(context.Background(), &api.GetJobStatusRequest{JobId: jobID})
	if nil != err {
		logAndExit("get job status failed, reason: %v\n", err)
	}
	status := getJobStatusResponse.Status
	t, _ := ptypes.Timestamp(status.Time)

	var msg string
	if status.Code == api.JobStatusCode_JOB_STOPPED {
		msg = fmt.Sprintf("Job %v stopped normally at %v ", jobID, t)
	} else {
		msg = fmt.Sprintf("Job %v stopped with error at %v\n%s", jobID, t, status.Msg)
	}
	printAndLog(msg)
	return status
}

func printProgress(jp *api.GetCurrentProgressResponse) {
	if enablePartition {
		printProgressByPartition(jp)
	} else {
		printProgressStatistics(jp)
	}
}

func printProgressByPartition(jp *api.GetCurrentProgressResponse) {
	for _, partition := range jp.PartitionRecords {
		if partition.Record.BeginOffset < partition.Record.EndOffset {
			s := fmt.Sprintf(withParDataLineFormat, partition.Record.PartitionId,
				ptypes.TimestampString(partition.Record.StartTime), ptypes.TimestampString(partition.Record.EndTime),
				partition.Record.BeginOffset, partition.Record.EndOffset, partition.MsgSize)
			printAndLog(s)
		}
	}
}

func printProgressStatistics(jp *api.GetCurrentProgressResponse) {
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
