package flow

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/trigger"
)

func NewThrottle(consumerID string, bufferSize int) *ThrottleImpl {
	return &ThrottleImpl{
		dataChannel: make(chan FlowData, bufferSize),
		consumer:    consumerID,
		drained:     trigger.NewTrigger(false),
	}
}

type ThrottleImpl struct {
	consumer    string
	dataChannel chan FlowData
	drained     *trigger.Trigger
}

func (t *ThrottleImpl) Close() {
	close(t.dataChannel)
	gpss.Glogger.Debugf("Channel %s is closed", t.consumer)
}

func (t *ThrottleImpl) Put(ctx context.Context, data FlowData) int64 {
	select {
	case t.dataChannel <- data:
		return int64(len(data.GetData()))
	case <-ctx.Done():
		return -1
	}
}

func (t *ThrottleImpl) Get(ctx context.Context) FlowData {
	if t.drained.Get() {
		return nil
	}
	select {
	case dataAndMetadata, ok := <-t.dataChannel:
		if ok {
			return dataAndMetadata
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
