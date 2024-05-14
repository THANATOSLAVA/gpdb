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

	MessageNumber int64
	MessageSize   int64
}

func (r *OffsetRecorder) AfterSentToDownstream(flowData flow.FlowData) {

	switch data := flowData.(type) {
	case *StreamFlowData:
		{
			stream := data.GetStream()
			offset := data.GetOffset()
			if _, ok := r.beginOffsets[stream]; !ok {
				r.beginOffsets[stream] = offset
			}
			if prev, ok := r.endOffsets[stream]; !ok || offset > prev {
				r.endOffsets[stream] = offset
			}
			return
		}
	// Unlike Stream jobs, queue in rabbitmq has no absolute offset.
	// Thus, we can only record relative offset from beginning to end for queue jobs.
	case *QueueFlowData:
		{
			queue := data.GetQueue()
			messageNum := len(data.Data)
			if _, ok := r.beginOffsets[queue]; !ok {
				r.beginOffsets[queue] = 0
			}
			if _, ok := r.endOffsets[queue]; !ok {
				r.endOffsets[queue] = 0
			} else {
				r.endOffsets[queue] += int64(messageNum)
			}
			return
		}
	}
}

func (r *OffsetRecorder) GetOffsets() (map[string]int64, map[string]int64) {
	return r.beginOffsets, r.endOffsets
}

func (r *OffsetRecorder) Reset() {
	r.beginOffsets = map[string]int64{}
	r.endOffsets = map[string]int64{}
	r.MessageNumber = 0
	r.MessageSize = 0
}

func NewOffsetRecorder() *OffsetRecorder {
	return &OffsetRecorder{}
}

func (r *OffsetRecorder) GetTotalMsgs() int64 {
	return r.MessageNumber
}

func (r *OffsetRecorder) RecordDataflow(info flow.FlowData) {
	dataSet := info.GetData()
	for _, data := range dataSet {
		r.MessageSize += int64(data.Len())
	}
	r.MessageNumber += 1
}

func (r *OffsetRecorder) GetRecord(startTime, endTime time.Time) []ProgressRecord {
	records := make([]ProgressRecord, 0)
	var offset BatchOffset
	for stream, endOffset := range r.endOffsets {
		offset.Beginning = r.beginOffsets[stream]
		offset.Ending = endOffset
		if offset.Beginning <= endOffset {
			records = append(records, ProgressRecord{
				JobHistoryRecordV1: JobHistoryRecordV1{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: offset.Beginning,
					EndOffset:   offset.Ending,
					PartitionID: RABBITMQ_PARTITION},
				MsgSize:  r.MessageSize,
				MsgCount: r.MessageNumber})
		}
	}

	return records
}

func (r *OffsetRecorder) Report(plogger gpss.Logger) {
	for _, offset := range r.endOffsets {
		plogger.Infof("Partition %v at offset %v", RABBITMQ_PARTITION, offset-1)
	}
}
