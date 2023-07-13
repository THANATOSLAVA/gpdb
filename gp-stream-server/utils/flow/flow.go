package flow

import (
	"context"
	"github.com/pivotal/gp-stream-server/server/format"
)

var _ FlowData = (*DefaultFlowData)(nil)

// FlowData is used in PutFlow and GetFlow
type FlowData interface {
	GetData() []*format.FData
	RowCount() int
	Free()
}

// DefaultFlowData contains only flow data
type DefaultFlowData struct {
	Data []*format.FData
}

func (flowData *DefaultFlowData) RowCount() int {
	return len(flowData.Data)
}

// GetData returns row data
func (flowData *DefaultFlowData) GetData() []*format.FData {
	return flowData.Data
}

func (flowData *DefaultFlowData) Free() {
	rows := flowData.GetData()
	for _, row := range rows {
		row.Free()
	}
}

// PutFlow acts as write side of the flow
type PutFlow interface {
	// Put sends the FlowData to the other side.
	// Returns non-negative number for success.
	// Returns negative number otherwise like timeout, error etc.
	Put(context.Context, FlowData) int64

	// Close indicate that no more data will be sent in the future
	Close()
}

// GetFlow acts as the read side of the flow
type GetFlow interface {
	// Get retrieve FlowData from the flow.
	// Returns non nil value when success.
	// Returns nil otherwise.
	Get(context.Context) FlowData

	// IsDrained tells whether there's still data in the flow.
	// true: there's no more data
	// false: there's more data
	IsDrained() bool
}
