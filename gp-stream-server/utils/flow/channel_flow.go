package flow

import (
	"context"
	"sync"
)

type ChannelFlow struct {
	channel chan FlowData
	closed  bool
	group   sync.WaitGroup
	drained bool
	lock    sync.RWMutex
}

func NewChannel() *ChannelFlow {
	return &ChannelFlow{
		channel: nil,
		closed:  true,
		drained: false,
	}
}

// return the number of rows written to the flow
// return 0 means timeout
// return -1 means the flow has been closed
func (cf *ChannelFlow) Put(ctx context.Context, data FlowData) int64 {
	if cf.closed {
		cf.group.Wait()
		return -1
	}

	cf.group.Add(1)
	defer cf.group.Done()

	select {
	case cf.channel <- data:
		return int64(len(data.GetData()))
	case <-ctx.Done():
		return 0
	}
}

func (cf *ChannelFlow) Get(ctx context.Context) FlowData {
	select {
	case data, ok := <-cf.channel:
		if ok {
			return data
		}
		// there is a race condition!
		cf.lock.Lock()
		cf.drained = true
		cf.lock.Unlock()
		return nil
	case <-ctx.Done():
		return nil
	}
}

func (cf *ChannelFlow) Open() {
	if !cf.closed {
		return
	}
	cf.channel = make(chan FlowData)
	cf.closed = false
}

func (cf *ChannelFlow) Close() {
	cf.closed = true
	cf.group.Wait()
	if cf.channel != nil {
		close(cf.channel)
	}
}

func (cf *ChannelFlow) IsDrained() bool {
	cf.lock.RLock()
	defer cf.lock.RUnlock()
	return cf.drained
}
