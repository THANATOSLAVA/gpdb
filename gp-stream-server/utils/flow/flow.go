package flow

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/pivotal/gp-stream-server/server/format"
)

var _ FlowData = (*DefaultFlowData)(nil)

// FlowData is used in PutFlow and GetFlow,
// it contains a slice of row, each row is held by format.FData
type FlowData interface {

	// GetData returns all rows
	GetData() []*format.FData

	// RowCount returns the count of rows
	RowCount() int

	// TotalBytes returns the total size in bytes of all rows
	TotalBytes() int64

	// UpdateTimestamp will set the timestamp of data to time.now() and return the previous timestamp
	UpdateTimestamp() int64

	// Free will free the underlying memory held by data
	Free()
}

// DefaultFlowData contains only flow data
type DefaultFlowData struct {
	rowCount int
	// totalBytes should be calculated when DefaultFlowData is initialized,
	// so even Free() is invoked sometime, totalBytes remains constant,
	// otherwise there may be a data race when TotalBytes() and Free() is invoked concurrently
	// and TotalBytes() can't return the correct value
	totalBytes int64
	timestamp  int64
	data       []*format.FData
}

func (flowData *DefaultFlowData) GetData() []*format.FData {
	return flowData.data
}

func (flowData *DefaultFlowData) RowCount() int {
	return flowData.rowCount
}

func (flowData *DefaultFlowData) TotalBytes() int64 {
	return flowData.totalBytes
}

func (flowData *DefaultFlowData) UpdateTimestamp() int64 {
	return atomic.SwapInt64(&(flowData.timestamp), time.Now().UnixNano())
}

func (flowData *DefaultFlowData) Free() {
	for _, row := range flowData.data {
		row.Free()
	}
}

func NewDefaultFlowData(data []*format.FData) *DefaultFlowData {
	var (
		rowCount   = len(data)
		totalBytes int64
	)
	for _, row := range data {
		if row == nil {
			continue
		}
		totalBytes += int64(row.Len())
	}
	return &DefaultFlowData{
		rowCount:   rowCount,
		totalBytes: totalBytes,
		timestamp:  time.Now().UnixNano(),
		data:       data,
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
