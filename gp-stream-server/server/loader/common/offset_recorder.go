package common

import (
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var _ BatchListener = (*OffsetRecorder)(nil)

type OffsetRecorder struct {
	// stream(partition) -> begin offset
	beginOffsets map[string]int64
	// stream(partition) -> end offset
	endOffsets map[string]int64
}

func (r *OffsetRecorder) AfterSentToDownstream(flowData flow.FlowData) {
	if data, ok := flowData.(*StreamFlowData); ok {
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
}

func (r *OffsetRecorder) GetOffsets() (map[string]int64, map[string]int64) {
	return r.beginOffsets, r.endOffsets
}

func (r *OffsetRecorder) Reset() {
	r.beginOffsets = map[string]int64{}
	r.endOffsets = map[string]int64{}
}

func NewOffsetRecorder() *OffsetRecorder {
	return &OffsetRecorder{}
}
