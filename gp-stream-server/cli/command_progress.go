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
		getProgress(jobid, client)
	},
}

func getProgress(jobid *api.JobID, client api.GpkafkaClient) *api.JobStatus {
	progress, err := client.GetCurrentProgress(context.Background(), jobid)
	gplog.FatalOnError(err)
	fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
	for {
		msg, err := progress.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			gplog.FatalOnError(err)
		}

		for _, partition := range msg.PartitionRecords {
			if partition.BeginOffset < partition.EndOffset {
				s := fmt.Sprintf("%v\t%v\t%v\t%v\t%v", partition.PartitionID,
					ptypes.TimestampString(partition.StartTime), ptypes.TimestampString(partition.EndTime),
					partition.BeginOffset, partition.EndOffset)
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
