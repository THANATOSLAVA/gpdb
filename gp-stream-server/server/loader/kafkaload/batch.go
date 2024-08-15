package kafkaload

import (
	"context"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
)

// Batch controls data flows between kafka reader and gpfdist.
// There are 2 conditions for batch to finish: batch size and interval.
// In addition, idle duration controls the initial wait time for the
// first data from kafka.
// Batch implements the GetFlow interface, when Get() returns nil,
// it means one of the conditions is met.
type Batch struct {
	batchFlow flow.GetFlow

	//metadata store
	processHistory func(KafkaDataInfo)
	ch             chan flow.FlowData
	batchSize      int64
	interval, idle time.Duration

	rowNum int64
	empty  bool

	metric *flow.BatchMetric
}

// NewBatch returns a Batch
func NewBatch(batchSize int64, interval, idle time.Duration,
	processHistory func(KafkaDataInfo), batchFlow flow.GetFlow) *Batch {
	batch := &Batch{
		batchFlow:      batchFlow,
		processHistory: processHistory,
		batchSize:      batchSize,
		interval:       interval,
		idle:           idle,
		metric:         flow.NewBatchMetric(),
	}
	return batch
}

// Start fires the batch worker which pulls data from kafka and rediret to gpfdist
func (b *Batch) Start() (chan struct{}, chan KafkaDataInfo) {
	b.rowNum = 0
	b.empty = true
	b.ch = make(chan flow.FlowData)
	ready := make(chan struct{})
	infoCh := make(chan KafkaDataInfo)
	go b.worker(ready, infoCh)
	return ready, infoCh
}

func (b *Batch) worker(ready chan struct{}, infoCh chan KafkaDataInfo) {
	var fd flow.FlowData

	ctx := context.Background()
	// dummy cancel function for context
	fn := func() {}

	defer func() {
		fn()
		close(b.ch)
		close(ready)
		close(infoCh)
	}()

	if b.idle > 0 {
		// If idle timeout is set, replace context and cancel function.
		ctx, fn = context.WithTimeout(ctx, b.idle)
	}

	// Get data from batchFlow the first time.
	// If idle timeout is not set, wait forever like before.
	// If idle timeout is set, quit early if no data is returned.
	fd = b.batchFlow.Get(ctx)

	if fd == nil {
		return
	}

	ready <- struct{}{}

	if b.interval > 0 {
		// Set timeout for batch interval. Don't chain context here
		// to prevent idle timeout to kick in early.
		ctx, fn = context.WithTimeout(context.Background(), b.interval)
		defer fn()
	}
	info := fd.(*KafkaFlowData).GetInfo()
	infoCh <- info
	for {
		// Ownership of fd is transferred to the other side of the
		// channel(gpfdist), and will be released there. We can't
		// use it for metadata process. Retrieve the necessary
		// information before transfer.
		info := fd.(*KafkaFlowData).GetInfo()
		b.ch <- fd

		b.empty = false
		if b.processHistory != nil {
			b.processHistory(info)
		}
		b.rowNum += int64(len(info.MessageSize))
		if b.batchSize != 0 && b.rowNum >= b.batchSize {
			break
		}
		// return one poll batch size of data if offsets are not aligned
		if !info.Aligned && b.rowNum > 0 {
			break
		}
		fd = b.batchFlow.Get(ctx)
		if fd == nil {
			break
		}
	}
}

// Get data from flow
func (b *Batch) Get(ctx context.Context) flow.FlowData {
	select {
	case fd, ok := <-b.ch:
		if ok {
			b.metric.Add(fd)
		}
		return fd
	case <-ctx.Done():
		return nil
	}
}

// IsDrained represents whether there's more data from source side
func (b *Batch) IsDrained() bool {
	return b.batchFlow.IsDrained()
}

func (b *Batch) Metric() *flow.BatchMetric {
	return b.metric
}
