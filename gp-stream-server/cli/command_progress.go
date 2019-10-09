package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/golang/protobuf/ptypes"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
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

var ProgressCmd = &cobra.Command{
	Use:   "progress [job name]",
	Short: "progress loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("Job name is needed")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		setup()

		addr := fmt.Sprintf("%v:%v", gpssHost, gpssPort)
		conn, err := grpc.Dial(addr, grpc.WithInsecure())
		gplog.FatalOnError(err)
		client := api.NewGpkafkaClient(conn)
		id := args[0]
		jobid := &api.JobID{
			ID: id,
		}
		getProgress(jobid, client, enablePartition)
	},
}

func init() {
	ProgressCmd.PersistentFlags().BoolVar(&enablePartition, "partition", false, "display progress info by partition")
}

func getProgress(jobid *api.JobID, client api.GpkafkaClient, enablePartition bool) *api.JobStatus {
	progress, err := client.GetCurrentProgress(context.Background(), jobid)
	gplog.FatalOnError(err)
	if enablePartition {
		fmt.Println(withParRawHeaderLineFormat)
	} else {
		fmt.Println(noParHeaderLineFormat)
	}

	for {
		msg, err := progress.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			gplog.FatalOnError(err)
		}
		if enablePartition {
			for _, partition := range msg.PartitionRecords {
				if partition.Record.BeginOffset < partition.Record.EndOffset {
					s := fmt.Sprintf(withParDataLineFormat, partition.Record.PartitionID,
						ptypes.TimestampString(partition.Record.StartTime), ptypes.TimestampString(partition.Record.EndTime),
						partition.Record.BeginOffset, partition.Record.EndOffset, partition.MsgSize)
					fmt.Println(s)
					gplog.Debug(s)
				}
			}
		} else {
			var totalMsgNum, totalMsgSize int64
			for _, partition := range msg.PartitionRecords {
				if partition.Record.BeginOffset < partition.Record.EndOffset {
					totalMsgNum += partition.Record.EndOffset - partition.Record.BeginOffset
					totalMsgSize += partition.MsgSize
				}
			}
			firstPartition := msg.PartitionRecords[0]
			lastPartition := msg.PartitionRecords[len(msg.PartitionRecords)-1]
			if firstPartition != nil && lastPartition != nil {
				s := fmt.Sprintf(noParDataLineFormat, ptypes.TimestampString(firstPartition.Record.StartTime),
					ptypes.TimestampString(lastPartition.Record.EndTime),
					totalMsgNum, totalMsgSize,
					msg.InsertedRecords, msg.RejectedRecords)
				fmt.Println(s)
				gplog.Debug(s)
			}
		}
	}

	status, err := client.GetJobStatus(context.Background(), jobid)
	gplog.FatalOnError(err)
	t, _ := ptypes.Timestamp(status.Time)

	var msg string
	if status.Code == api.JobStatusCode_Stopped {
		msg = fmt.Sprintf("Job %v stopped normally at %v ", jobid.ID, t)
	} else {
		msg = fmt.Sprintf("Job %v stopped with error at %v\n%s", jobid.ID,
			t, status.Msg)
	}
	fmt.Println(msg)
	gplog.Debug(msg)
	return status
}
