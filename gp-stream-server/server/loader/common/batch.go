package common

import (
	"context"
	"errors"
	"time"

	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

// Batch controls data flows between source reader and gpfdist.
// There are 2 conditions for batch to finish: batch size and interval.
// Batch implements the GetFlow interface, when Get() returns nil,
// it means one of the conditions is met.

var _ flow.FlowData = (*QueueFlowData)(nil)
var _ flow.FlowData = (*StreamFlowData)(nil)
var _ flow.FlowData = (*SuperStreamFlowData)(nil)
var _ flow.FlowData = (*TupleFlowData)(nil)

const (
	BatchQuitReasonIntervalExceeded BatchQuitReason = iota + 1
	BatchQuitReasonBatchSizeExceeded
	BatchQuitReasonUpstreamClosed
	BatchQuitReasonCanceled
)

// BatchListener is a callback to interact with batch
type BatchListener interface {
	AfterSentToDownstream(data flow.FlowData)
}

type StreamFlowData struct {
	flow.DefaultFlowData
	Stream      string
	BeginOffset int64
	EndOffset   int64
}

func (data *StreamFlowData) GetStream() string {
	return data.Stream
}

func (data *StreamFlowData) WithStream(stream string) *StreamFlowData {
	data.Stream = stream
	return data
}

func (data *StreamFlowData) WithBeginOffset(offset int64) *StreamFlowData {
	data.BeginOffset = offset
	return data
}

func (data *StreamFlowData) WithEndOffset(offset int64) *StreamFlowData {
	data.EndOffset = offset
	return data
}

func NewStreamFlowData(data []*format.FData) *StreamFlowData {
	dfd := flow.NewDefaultFlowData(data)
	return &StreamFlowData{DefaultFlowData: *dfd}
}

type PartitionStatistics struct {
	BeginOffset  int64
	EndOffset    int64
	MessageCount int64
	MessageSize  int64
}

type SuperStreamFlowData struct {
	flow.DefaultFlowData
	SuperStream string
	Statistics  map[string]*PartitionStatistics
}

func (data *SuperStreamFlowData) GetSuperStream() string {
	return data.SuperStream
}

func (data *SuperStreamFlowData) GetStatistics() map[string]*PartitionStatistics {
	return data.Statistics
}

func (data *SuperStreamFlowData) WithSuperStream(superStream string) *SuperStreamFlowData {
	data.SuperStream = superStream
	return data
}

func (data *SuperStreamFlowData) WithStatistics(statistics map[string]*PartitionStatistics) *SuperStreamFlowData {
	data.Statistics = statistics
	return data
}

func NewSuperStreamFlowData(data []*format.FData) *SuperStreamFlowData {
	dfd := flow.NewDefaultFlowData(data)
	return &SuperStreamFlowData{DefaultFlowData: *dfd}
}

type QueueFlowData struct {
	flow.DefaultFlowData
	Queue       string
	BeginOffset int64
	EndOffset   int64
}

func (data *QueueFlowData) GetQueue() string {
	return data.Queue
}

func (data *QueueFlowData) WithBeginOffset(offset int64) *QueueFlowData {
	data.BeginOffset = offset
	return data
}

func (data *QueueFlowData) WithEndOffset(offset int64) *QueueFlowData {
	data.EndOffset = offset
	return data
}

func (data *QueueFlowData) WithQueue(queue string) *QueueFlowData {
	data.Queue = queue
	return data
}

func NewQueueFlowData(data []*format.FData) *QueueFlowData {
	dfd := flow.NewDefaultFlowData(data)
	return &QueueFlowData{DefaultFlowData: *dfd}
}

type TupleFlowData struct {
	flow.DefaultFlowData
	tuples []Tuple
}

func (data *TupleFlowData) RowCount() int {
	return len(data.tuples)
}

func (data *TupleFlowData) GetTuples() []Tuple {
	return data.tuples
}

func NewTupleFlowData(tuples []Tuple) *TupleFlowData {
	return &TupleFlowData{tuples: tuples}
}

var quitReasonStrings = []string{"unknown", "interval exceeded", "batch size exceeded", "upstream closed", "canceled"}

type BatchQuitReason int

func (reason BatchQuitReason) String() string {
	return quitReasonStrings[reason]
}

type Batch struct {
	upstream   flow.GetFlow
	downstream chan flow.FlowData
	wait       chan BatchQuitReason
	batchSize  int64
	interval   time.Duration
	listeners  []BatchListener

	Rows   int64
	metric *flow.BatchMetric
}

// NewBatch returns a Batch
func NewBatch(batchSize int64, interval time.Duration) *Batch {
	batch := &Batch{
		batchSize: batchSize,
		interval:  interval,
		wait:      make(chan BatchQuitReason),
		metric:    flow.NewBatchMetric(),
	}
	return batch
}

// Start fires the batch worker which pulls data from upstream and redirect to downstream
// A paired Wait() must be called to wait for the batch finished, then the quit reason is returned and wait channel is drained
func (batch *Batch) Start(ctx context.Context) chan struct{} {
	batch.Rows = 0
	batch.downstream = make(chan flow.FlowData)
	ready := make(chan struct{})
	go func() {
		reason := batch.execute(ctx, ready)
		batch.wait <- reason
	}()
	return ready
}

// Wait waits until the batch finished and return the quit reason
func (batch *Batch) Wait() BatchQuitReason {
	return <-batch.wait
}

func (batch *Batch) LinkUpstream(upstream flow.GetFlow) {
	batch.upstream = upstream
}

func (batch *Batch) AddListener(listener BatchListener) {
	batch.listeners = append(batch.listeners, listener)
}

// Get read and return data from downstream channel
// the method is called by our downstream (pull mode)
func (batch *Batch) Get(ctx context.Context) flow.FlowData {
	select {
	case flowData, ok := <-batch.downstream:
		if ok {
			batch.metric.Add(flowData)
		}
		return flowData
	case <-ctx.Done():
		return nil
	}
}

// IsDrained represents whether there's more data from upstream
func (batch *Batch) IsDrained() bool {
	return batch.upstream.IsDrained()
}

func (batch *Batch) execute(batchCtx context.Context, ready chan struct{}) (quitReason BatchQuitReason) {
	var (
		flowData flow.FlowData
		// pullCtx is the context used when pulling data from upstream
		pullCtx, pullCancel = context.WithCancel(batchCtx)
	)
	defer func() {
		if quitReason == 0 {
			if errors.Is(batchCtx.Err(), context.Canceled) {
				quitReason = BatchQuitReasonCanceled
			} else if errors.Is(pullCtx.Err(), context.DeadlineExceeded) {
				quitReason = BatchQuitReasonIntervalExceeded
			} else {
				quitReason = BatchQuitReasonUpstreamClosed
			}
		}
		pullCancel()
		close(ready)
		close(batch.downstream)
	}()

	if flowData = batch.upstream.Get(pullCtx); flowData == nil {
		return
	}
	ready <- struct{}{}

	// The interval countdown will not start until data arrives.
	if batch.interval > 0 {
		pullCtx, pullCancel = context.WithTimeout(pullCtx, batch.interval)
		defer pullCancel()
	}

	for {
		// flowData must not be nil here, we must ensure flowData is sent to downstream except when batch is canceled
		select {
		case <-batchCtx.Done():
			return
		case batch.downstream <- flowData:
		}

		for _, listener := range batch.listeners {
			listener.AfterSentToDownstream(flowData)
		}
		batch.Rows += int64(flowData.RowCount())
		if batch.batchSize != 0 && batch.Rows >= batch.batchSize {
			return BatchQuitReasonBatchSizeExceeded
		}

		// pull data from upstream
		if flowData = batch.upstream.Get(pullCtx); flowData == nil {
			return
		}
	}
}

func (batch *Batch) Metric() *flow.BatchMetric {
	return batch.metric
}
