package kafkaload

import (
	"context"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/trigger"
)

type BatchController struct {
	BatchSize  int64
	Interval   time.Duration
	finished   *trigger.Trigger
	rowNum     int64
	ctx        context.Context
	abortFunc  func()
	hasMessage bool
}

func NewBatchController(batchsize int64, interval time.Duration) *BatchController {
	batchCt := &BatchController{
		BatchSize: batchsize,
		Interval:  interval,
	}
	return batchCt
}

func (batchCt *BatchController) start() {
	batchCt.finished = trigger.NewTrigger(false)
	batchCt.rowNum = 0
	batchCt.hasMessage = false

	if batchCt.Interval > 0 {
		batchCt.ctx, batchCt.abortFunc = context.WithTimeout(context.Background(), batchCt.Interval)
	} else {
		batchCt.ctx = context.Background()
	}
}

func (batchCt *BatchController) stop() {
	batchCt.finished.Set()
}

func (batchCt *BatchController) add(flowData flow.FlowData) {
	batchCt.hasMessage = true
	batchCt.rowNum += int64(len(flowData.GetData()))
	if batchCt.BatchSize > 0 && batchCt.rowNum >= batchCt.BatchSize {
		batchCt.stop()
	}
}

//get from channel timeout
func (batchCt *BatchController) afterTimeout() {
	//If timeout and rowNum is 0, should continue to get data and not end the batch
	if batchCt.rowNum == 0 && batchCt.Interval > 0 && !batchCt.hasMessage {
		//restart the batch
		batchCt.start()
	} else {
		batchCt.stop()
	}
}

func (batchCt *BatchController) isEnd() bool {
	return batchCt.finished.Get()
}
