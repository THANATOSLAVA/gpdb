package common

import (
	"context"
	"errors"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
)

// Batch controls data flows between source reader and gpfdist.
// There are 2 conditions for batch to finish: batch size and interval.
// Batch implements the GetFlow interface, when Get() returns nil,
// it means one of the conditions is met.

var _ flow.FlowData = (*QueueFlowData)(nil)
var _ flow.FlowData = (*StreamFlowData)(nil)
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
	Stream string
	Offset int64
}

func (data *StreamFlowData) GetStream() string {
	return data.Stream
}

func (data *StreamFlowData) GetOffset() int64 {
	return data.Offset
}

type QueueFlowData struct {
	flow.DefaultFlowData
	DeliveryTag uint64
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
	Rows       int64
}

// NewBatch returns a Batch
func NewBatch(batchSize int64, interval time.Duration) *Batch {
	batch := &Batch{
		batchSize: batchSize,
		interval:  interval,
		wait:      make(chan BatchQuitReason),
	}
	return batch
}

// Start fires the batch worker which pulls data from upstream and redirect to downstream
// A paired Wait() must be called to wait for the batch finished, then the quit reason is returned and wait channel is drained
func (batch *Batch) Start(ctx context.Context) {
	batch.Rows = 0
	batch.downstream = make(chan flow.FlowData)

	go func() {
		reason := batch.execute(ctx)
		batch.wait <- reason
	}()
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
	case flowData := <-batch.downstream:
		return flowData
	case <-ctx.Done():
		return nil
	}
}

// IsDrained represents whether there's more data from upstream
func (batch *Batch) IsDrained() bool {
	return batch.upstream.IsDrained()
}

func (batch *Batch) execute(ctx context.Context) (quitReason BatchQuitReason) {
	var (
		flowData flow.FlowData
		cancel   context.CancelFunc
	)

	ctx, cancel = context.WithCancel(ctx)

	defer func() {
		if quitReason == 0 {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				quitReason = BatchQuitReasonIntervalExceeded
			} else if errors.Is(ctx.Err(), context.Canceled) {
				quitReason = BatchQuitReasonCanceled
			} else {
				quitReason = BatchQuitReasonUpstreamClosed
			}
		}
		cancel()
		close(batch.downstream)
	}()

	if flowData = batch.upstream.Get(ctx); flowData == nil {
		return
	}

	// The interval countdown will not start until data arrives.
	if batch.interval > 0 {
		ctx, cancel = context.WithTimeout(ctx, batch.interval)
		defer cancel()
	}

	for {
		select {
		case <-ctx.Done():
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
		if flowData = batch.upstream.Get(ctx); flowData == nil {
			return
		}
	}
}
