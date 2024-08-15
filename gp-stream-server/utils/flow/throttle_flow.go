package flow

import (
	"context"
	"sync"

	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/trigger"
)

func NewThrottle(consumerID string, bufferSize int) *ThrottleImpl {
	return &ThrottleImpl{
		buffer:   make(chan FlowData, bufferSize),
		consumer: consumerID,
		drained:  trigger.NewTrigger(false),
		metric:   NewThrottleMetric(bufferSize),
	}
}

type ThrottleImpl struct {
	services.JobLogger

	mu       sync.RWMutex
	closed   bool
	consumer string
	buffer   chan FlowData
	drained  *trigger.Trigger

	metric *ThrottleMetric
}

func (t *ThrottleImpl) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		t.Warnf("throttle for job:%s already closed", t.consumer)
		return
	}
	close(t.buffer)
	t.closed = true
	t.Debugf("Channel %s is closed", t.consumer)
}

func (t *ThrottleImpl) Put(ctx context.Context, data FlowData) int64 {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.closed {
		return -1
	}
	select {
	case t.buffer <- data:
		t.metric.AddReaderLatency(data)
		t.metric.AddQueueSize(len(t.buffer))
		return int64(data.RowCount())
	case <-ctx.Done():
		return -1
	}
}

func (t *ThrottleImpl) Get(ctx context.Context) FlowData {
	if t.drained.Get() {
		return nil
	}
	select {
	case data, ok := <-t.buffer:
		if ok {
			t.metric.AddThrottleLatency(data)
			return data
		}
		t.drained.Set()
		return nil
	case <-ctx.Done():
		return nil
	}

}

func (t *ThrottleImpl) IsDrained() bool {
	return t.drained.Get()
}

func (t *ThrottleImpl) Metric() *ThrottleMetric {
	return t.metric
}
