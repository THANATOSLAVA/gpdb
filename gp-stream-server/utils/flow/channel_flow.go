package flow

import (
	"sync"
	"time"
)

type ChannelFlow struct {
	channel chan [][]byte
	timeout time.Duration
	closed  bool
	group   sync.WaitGroup
}

func NewChannel(timeout time.Duration) *ChannelFlow {
	return &ChannelFlow{
		channel: make(chan [][]byte),
		timeout: timeout,
		closed:  false,
	}
}

// return the number of rows written to the flow
// return 0 means timeout
// return -1 means the flow has been closed
func (cf *ChannelFlow) Put(data [][]byte) int64 {
	if cf.closed {
		cf.group.Wait()
		return -1
	}

	cf.group.Add(1)
	defer cf.group.Done()
	select {
	case cf.channel <- data:
		return int64(len(data))
	case <-time.After(cf.timeout):
		return 0
	}
}
func (cf *ChannelFlow) Get() [][]byte {
	data, ok := <-cf.channel
	if ok {
		return data
	}
	return nil
}

func (cf *ChannelFlow) Close() {
	cf.closed = true
	cf.group.Wait()
	close(cf.channel)
}

func (cf *ChannelFlow) Open() {
	cf.closed = false
}
