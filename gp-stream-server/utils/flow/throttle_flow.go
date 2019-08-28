package flow

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

func NewThrottle(consumerID string) *ThrottleImpl {
	return &ThrottleImpl{
		dataChannel: make(chan FlowData),
		/*finishPutChannel and finishGetChannel must be
		buffer channel, because kafkareader may read data
		after job AbortPut, or gpfdist may get data
		after job AbortGet
		*/
		finishPutChannel: make(chan bool, 1),
		finishGetChannel: make(chan bool, 1),
		consumer:         consumerID,
	}
}

type ThrottleImpl struct {
	consumer string

	dataChannel chan FlowData

	finishPutChannel chan bool
	finishGetChannel chan bool
}

//As finishGetChannel is a
// buffer channel, we need to clean them
func (t *ThrottleImpl) Reset() {
	select {
	case <-t.finishGetChannel:
	default:
	}
}

func (t *ThrottleImpl) Close() {
	close(t.dataChannel)
	gplog.Debug("Channel %s is closed", t.consumer)
}

func (t *ThrottleImpl) AbortPut() {
	select {
	case t.finishPutChannel <- true:
	default:
		return
	}
}

//Need to use flag t.closed. Because there are several
// readers will call Put , but AbortPut can only be called
//once.
func (t *ThrottleImpl) Put(data FlowData) int64 {
	select {
	case t.dataChannel <- data:
		return int64(len(data.GetData()))
	case <-t.finishPutChannel:
		t.AbortPut()
	}
	return 0
}

func (t *ThrottleImpl) Get() FlowData {
	select {
	case dataAndMetadata, ok := <-t.dataChannel:
		// channel is closed
		if !ok {
			return nil
		}
		return dataAndMetadata
	case <-t.finishGetChannel:
		gplog.Debug("channel get is canceled")
		t.AbortGet()
	}
	return nil
}

func (t *ThrottleImpl) AbortGet() {
	select {
	case t.finishGetChannel <- true:
	default:
		return
	}
}
