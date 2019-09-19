package flow

import (
	"context"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

func NewThrottle(consumerID string, bufferSize int) *ThrottleImpl {
	return &ThrottleImpl{
		dataChannel: make(chan FlowData, bufferSize),
		consumer:    consumerID,
		drained:     false,
	}
}

type ThrottleImpl struct {
	consumer string

	dataChannel chan FlowData

	drained bool
}

func (t *ThrottleImpl) Close() {
	close(t.dataChannel)
	gplog.Debug("Channel %s is closed", t.consumer)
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
	if t.drained {
		return nil
	}
	select {
	case dataAndMetadata, ok := <-t.dataChannel:
		if ok {
			return dataAndMetadata
		}
		t.drained = true
		return nil
	case <-ctx.Done():
		return nil
	}

}

func (t *ThrottleImpl) IsDrained() bool {
	return t.drained
}
