package common

import (
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

const RABBITMQ_PARTITION = 0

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
	var partition string

	switch data := flowData.(type) {
	case *SuperStreamFlowData:
		{
			partition = data.GetPartition()
			offset := data.GetOffset()
			if _, ok := r.beginOffsets[partition]; !ok {
				r.beginOffsets[partition] = offset
			}
			if prev, ok := r.endOffsets[partition]; !ok || offset > prev {
				r.endOffsets[partition] = offset
			}
		}
	case *StreamFlowData:
		{
			stream := data.GetStream()
			partition = stream
			offset := data.GetOffset()
			if _, ok := r.beginOffsets[stream]; !ok {
				r.beginOffsets[stream] = offset
			}
			if prev, ok := r.endOffsets[stream]; !ok || offset > prev {
				r.endOffsets[stream] = offset
			}
		}
	// Unlike Stream jobs, queue in rabbitmq has no absolute offset.
	// Thus, we can only record relative offset from beginning to end for queue jobs.
	case *QueueFlowData:
		{
			queue := data.GetQueue()
			partition = queue
			messageNum := data.RowCount()
			if _, ok := r.beginOffsets[queue]; !ok {
				r.beginOffsets[queue] = 0
			}
			if _, ok := r.endOffsets[queue]; !ok {
				r.endOffsets[queue] = 0
			} else {
				r.endOffsets[queue] += int64(messageNum)
			}
		}
	}

	if value, found := r.partitionMessageCount[partition]; found {
		r.partitionMessageCount[partition] = value + int64(flowData.RowCount())
	} else {
		r.partitionMessageCount[partition] = int64(flowData.RowCount())
	}

	if value, found := r.partitionMessageSize[partition]; found {
		r.partitionMessageSize[partition] = value + flowData.TotalBytes()
	} else {
		r.partitionMessageSize[partition] = flowData.TotalBytes()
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
					PartitionID: RABBITMQ_PARTITION},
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
