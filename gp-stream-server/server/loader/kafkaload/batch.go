package kafkaload

import (
	"context"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
)

type Batch struct {
	batchFlow flow.GetFlow
	getLock   sync.Mutex
	//metadata store
	batchController *BatchController
	historyStore    *KafkaHistoryStore
}

// NewBatch returns a Batch
func NewBatch(batchsize int64, interval time.Duration,
	historyStore *KafkaHistoryStore, batchFlow flow.GetFlow) *Batch {
	batchController := NewBatchController(batchsize, interval)
	batch := &Batch{
		batchFlow:       batchFlow,
		batchController: batchController,
		historyStore:    historyStore,
	}
	return batch
}

//*********** Get data from flow *****************
func (loadBatch *Batch) Get(context.Context) flow.FlowData {
	loadBatch.getLock.Lock()
	defer loadBatch.getLock.Unlock()
	data := loadBatch.getData()
	if data != nil {
		loadBatch.historyStore.ProcessMetadata(data.(*KafkaFlowData))
	}
	return data
}

//This critical function need to be tested, make it
// not to depend on historyStore
// Data available: FlowData
// Batch interval timeout: nil
// Reach batch size limit: FlowData
// Drain: nil
func (loadBatch *Batch) getData() flow.FlowData {
	if loadBatch.batchFlow.IsDrained() {
		return nil
	}
	var flowData flow.FlowData
	for !loadBatch.batchController.isEnd() {
		flowData = loadBatch.batchFlow.Get(loadBatch.batchController.ctx)
		if flowData != nil {
			loadBatch.batchController.add(flowData)
			return flowData
		}
		/*loadBatch.batchFlow.Get returns nil when channel is
		closed or timeout.
		*/
		//channel is closed, should endBatch
		if loadBatch.batchFlow.IsDrained() {
			loadBatch.batchController.stop()
			return nil
		}

		//get from channel timeout
		loadBatch.batchController.afterTimeout()
	}
	return nil
}

//Get flow interface implement
func (loadBatch *Batch) IsDrained() bool {
	return loadBatch.batchFlow.IsDrained()
}
