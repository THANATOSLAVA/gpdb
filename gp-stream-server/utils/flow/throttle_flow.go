package flow

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/atom"
)

func NewThrottle(consumerID string, bufferSize int) *ThrottleImpl {
	return &ThrottleImpl{
		dataChannel: make(chan FlowData, bufferSize),
		consumer:    consumerID,
	}
}

type ThrottleImpl struct {
	consumer    string
	dataChannel chan FlowData
	drained     atom.Bool
}

func (t *ThrottleImpl) Close() {
	close(t.dataChannel)
	gpss.Glogger.Debugf("Channel %s is closed", t.consumer)
}

func (t *ThrottleImpl) Put(data FlowData, ctx context.Context) int64 {
	select {
	case t.dataChannel <- data:
		return int64(len(data.GetData()))
	case <-ctx.Done():
	}
	return 0
}

func (t *ThrottleImpl) Get(ctx context.Context) FlowData {
	if t.drained.Load() {
		return nil
	}
	select {
	case dataAndMetadata, ok := <-t.dataChannel:
		if ok {
			return dataAndMetadata
		}
		t.drained.Store(true)
		return nil
	case <-ctx.Done():
		return nil
	}

}

func (t *ThrottleImpl) IsDrained() bool {
	return t.drained.Load()
}
