package common

import (
	"strconv"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var _ BatchListener = (*OffsetRecorder)(nil)

type OffsetRecorder struct {
	// stream(partition) -> begin offset
	beginOffsets map[string]int64
	// stream(partition) -> end offset
	endOffsets map[string]int64

	// queue/stream/partition -> message count
	partitionMessageCount map[string]int64

	// queue/stream/partition -> message size in bytes
	partitionMessageSize map[string]int64
}

func (r *OffsetRecorder) AfterSentToDownstream(flowData flow.FlowData) {
	switch data := flowData.(type) {
	case *SuperStreamFlowData:
		{
			for partition, ps := range data.GetStatistics() {
				if _, ok := r.beginOffsets[partition]; !ok {
					r.beginOffsets[partition] = ps.BeginOffset
				}
				if prev, ok := r.endOffsets[partition]; !ok || ps.EndOffset > prev {
					r.endOffsets[partition] = ps.EndOffset
				}
				r.updateMessageCountAndSize(partition, ps.MessageCount, ps.MessageSize)
			}
		}
	case *StreamFlowData:
		{
			stream := data.GetStream()
			if _, ok := r.beginOffsets[stream]; !ok {
				r.beginOffsets[stream] = data.BeginOffset
			}
			if prev, ok := r.endOffsets[stream]; !ok || data.EndOffset > prev {
				r.endOffsets[stream] = data.EndOffset
			}
			// all messages are from single partition
			r.updateMessageCountAndSize(stream, int64(flowData.RowCount()), flowData.TotalBytes())
		}
	// Unlike Stream jobs, queue in rabbitmq has no absolute offset.
	// Thus, we can only record relative offset from beginning to end for queue jobs.
	case *QueueFlowData:
		{
			queue := data.GetQueue()
			if _, ok := r.beginOffsets[queue]; !ok {
				r.beginOffsets[queue] = data.BeginOffset
			}
			if prev, ok := r.endOffsets[queue]; !ok || data.EndOffset > prev {
				r.endOffsets[queue] = data.EndOffset
			}
			// all messages are from single partition
			r.updateMessageCountAndSize(queue, int64(flowData.RowCount()), flowData.TotalBytes())
		}
	}
}

func (r *OffsetRecorder) GetOffsets() (map[string]int64, map[string]int64) {
	return r.beginOffsets, r.endOffsets
}

func (r *OffsetRecorder) Reset() {
	r.beginOffsets = map[string]int64{}
	r.endOffsets = map[string]int64{}
	r.partitionMessageCount = map[string]int64{}
	r.partitionMessageSize = map[string]int64{}
}

func NewOffsetRecorder() *OffsetRecorder {
	return &OffsetRecorder{}
}

func (r *OffsetRecorder) GetTotalMsgs() int64 {
	var total int64
	for _, count := range r.partitionMessageCount {
		total += count
	}
	return total
}

func (r *OffsetRecorder) GetRecord(startTime, endTime time.Time) []ProgressRecord {
	records := make([]ProgressRecord, 0)
	var offset BatchOffset
	for partition, endOffset := range r.endOffsets {
		offset.Beginning = r.beginOffsets[partition]
		offset.Ending = endOffset
		if offset.Beginning <= endOffset {
			records = append(records, ProgressRecord{
				JobHistoryRecordV1: JobHistoryRecordV1{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: offset.Beginning,
					EndOffset:   offset.Ending,
					PartitionID: r.partitionId(partition)},
				MsgSize:  r.partitionMessageSize[partition],
				MsgCount: r.partitionMessageCount[partition],
			})
		}
	}
	return records
}

func (r *OffsetRecorder) Report(progressLogger gpss.Logger) {
	for partition, offset := range r.endOffsets {
		progressLogger.Infof("Partition %v at offset %v", partition, offset-1)
	}
}

func (r *OffsetRecorder) updateMessageCountAndSize(partition string, messageCount, messageSize int64) {
	if value, found := r.partitionMessageCount[partition]; found {
		r.partitionMessageCount[partition] = value + messageCount
	} else {
		r.partitionMessageCount[partition] = messageCount
	}
	if value, found := r.partitionMessageSize[partition]; found {
		r.partitionMessageSize[partition] = value + messageSize
	} else {
		r.partitionMessageSize[partition] = messageSize
	}
}

// partitionId returns the int32 partition id from partition string
// for rabbitmq queue and stream, always return 0;
// for rabbitmq super stream, if super stream name is students, partitions are students-0, students-1...
// because gpsscli progress only supports int partitionId, so we return 0 for students-0 and 1 for students-1...
func (r *OffsetRecorder) partitionId(partition string) int32 {
	var (
		index       int
		partitionId int64
		err         error
	)
	if index = strings.LastIndex(partition, "-"); index == -1 {
		return 0
	}
	partition = partition[index+1:]
	if partitionId, err = strconv.ParseInt(partition, 10, 64); err != nil {
		return 0
	}
	return int32(partitionId)
}
