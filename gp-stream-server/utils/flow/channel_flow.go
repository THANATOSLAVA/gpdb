package flow

import (
	"context"
	"sync"
	"time"
)

type ChannelFlow struct {
	channel chan FlowData
	timeout time.Duration
	closed  bool
	group   sync.WaitGroup
	drained bool
}

func NewChannel(timeout time.Duration) *ChannelFlow {
	return &ChannelFlow{
		channel: nil,
		timeout: timeout,
		closed:  true,
		drained: false,
	}
}

// return the number of rows written to the flow
// return 0 means timeout
// return -1 means the flow has been closed
func (cf *ChannelFlow) Put(data FlowData, ctx context.Context) int64 {
	if cf.closed {
		cf.group.Wait()
		return -1
	}

	cf.group.Add(1)
	defer cf.group.Done()
	select {
	case cf.channel <- data:
		return int64(len(data.GetData()))
	case <-time.After(cf.timeout):
		return 0
	}
}

func (cf *ChannelFlow) Get(ctx context.Context) FlowData {
	data, ok := <-cf.channel
	if ok {
		return data
	}
	cf.drained = true
	return nil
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

//not used at all
func (cf *ChannelFlow) GetWithTimeout(timeoutCh <-chan time.Time) FlowData {
	return nil
}

func (cf *ChannelFlow) Reset() {

}

func (cf *ChannelFlow) AbortPut() {
	return
}

func (cf *ChannelFlow) IsDrained() bool {
	return cf.drained
}
