package kafkaload

import (
	"context"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

type Batch struct {
	engine       LoadEngine
	rowsInserted int64
	startTime    string
	endTime      string
	batchNum     uint64
	batchFlow    flow.GetFlow
	getLock      sync.Mutex
	//metadata store
	historyStore    HistoryStore
	batchController *BatchController
}

func NewBatch(engine LoadEngine, batchsize int64,
	interval time.Duration, historyStore HistoryStore, batchFlow flow.GetFlow) *Batch {

	batchController := NewBatchController(batchsize, interval)
	batch := &Batch{
		engine:          engine,
		batchNum:        uint64(0),
		historyStore:    historyStore,
		batchFlow:       batchFlow,
		batchController: batchController,
	}
	return batch
}

func (loadBatch *Batch) resetBatch() {
	loadBatch.rowsInserted = 0
	loadBatch.startTime = ""
	loadBatch.endTime = ""
	loadBatch.historyStore.Reset()
}

func (loadBatch *Batch) Run() {
	loadBatch.resetBatch()
	gplog.Debug("Start batch %d", loadBatch.batchNum)
	loadBatch.batchController.start()
	//insert data and history into gpdb in one transaction
	loadBatch.engine.Begin()
	panicked := true
	defer func() {
		if panicked {
			loadBatch.engine.Rollback()
			gplog.Debug("rollback the batch")
		}
	}()
	//record start time
	now, err := loadBatch.engine.GetConnection().GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch start time from DB")
	loadBatch.startTime = now

	loadBatch.rowsInserted = loadBatch.engine.Execute()
	now, err = loadBatch.engine.GetConnection().GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch end time from DB")
	loadBatch.endTime = now

	loadBatch.historyStore.SaveHistory(loadBatch.startTime, loadBatch.endTime)
	loadBatch.commit()
	panicked = false
}

func (loadBatch *Batch) GetInsertedRows() int64 {
	return loadBatch.rowsInserted
}

func (loadBatch *Batch) commit() {
	loadBatch.engine.Commit()
	loadBatch.batchNum++
}

func (loadBatch *Batch) GetBatchNum() uint64 {
	if loadBatch.batchNum == 0 {
		return 0
	}
	//batch num starts from 0
	return loadBatch.batchNum - 1
}

func (loadBatch *Batch) GetStartTime() string {
	return loadBatch.startTime
}

func (loadBatch *Batch) GetEndTime() string {
	return loadBatch.endTime
}

//*********** Get data from flow *****************
func (loadBatch *Batch) Get(context.Context) flow.FlowData {
	loadBatch.getLock.Lock()
	defer loadBatch.getLock.Unlock()
	data := loadBatch.getData()
	if data != nil {
		loadBatch.historyStore.ProcessMetadata(data)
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
