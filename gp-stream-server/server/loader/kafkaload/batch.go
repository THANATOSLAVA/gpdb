package kafkaload

import (
	"context"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
)

type Batch struct {
	loadengine   engine.LoadEngine
	rowsInserted int64
	rowsRejected int64
	startTime    string
	endTime      string
	batchNum     uint64
	batchFlow    flow.GetFlow
	getLock      sync.Mutex
	//metadata store
	historyStore    *KafkaHistoryStore
	batchController *BatchController

	jobname string
}

// BatchOption is the option for batch
type BatchOption struct {
	Loadengine   engine.LoadEngine
	Batchsize    int64
	Interval     time.Duration
	HistoryStore *KafkaHistoryStore
	BatchFlow    flow.GetFlow
	Name         string
}

// NewBatch returns a Batch
func NewBatch(option *BatchOption) *Batch {
	loadengine := option.Loadengine
	batchsize := option.Batchsize
	interval := option.Interval
	historyStore := option.HistoryStore
	batchFlow := option.BatchFlow
	batchController := NewBatchController(batchsize, interval)
	batch := &Batch{
		loadengine:      loadengine,
		batchNum:        uint64(0),
		historyStore:    historyStore,
		batchFlow:       batchFlow,
		batchController: batchController,
		jobname:         option.Name,
	}
	return batch
}

func (loadBatch *Batch) resetBatch() {
	loadBatch.rowsInserted = 0
	loadBatch.rowsRejected = 0
	loadBatch.startTime = ""
	loadBatch.endTime = ""
	loadBatch.historyStore.Reset()
}

func (loadBatch *Batch) Run() (err error) {
	loadBatch.resetBatch()
	gpss.Glogger.Debugf("Start batch %d", loadBatch.batchNum)
	loadBatch.batchController.start()
	//insert data and history into gpdb in one transaction
	err = loadBatch.loadengine.Begin()
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			// No way to handle error of Rollback.
			if e := loadBatch.loadengine.Rollback(); e != nil {
				gpss.Glogger.Debugf("rollback failed. %v+", e)
			}
			gpss.Glogger.Debugf("rollback the batch %v due to %v", loadBatch.batchNum, err)
		}
	}()

	//record start time
	now, err := loadBatch.loadengine.GetConnection().GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch start time from DB")
		return
	}

	loadBatch.startTime = now
	loadBatch.rowsInserted, err = loadBatch.loadengine.Execute()
	if err != nil {
		recovered, ok := err.(*ext.LogicalErrorRedirected)
		if !ok {
			// Non-recoverable error
			err = util.ErrWrap(err, "Failed to execute batch")
			return
		}
		gpss.Glogger.Warningf("Expression error encountered job %s batch %v: %v", loadBatch.jobname, loadBatch.batchNum, recovered)
		// Expression error is successfully recovered, continue loading.
	}
	now, err = loadBatch.loadengine.GetConnection().GetDBTime()
	if err != nil {
		err = util.ErrWrap(err, "Failed to get batch end time from DB")
		return
	}
	loadBatch.endTime = now

	err = loadBatch.historyStore.SaveHistory(loadBatch.startTime, loadBatch.endTime)
	if err != nil {
		err = util.ErrWrap(err, "Failed to SaveHistory")
		return
	}
	loadBatch.rowsRejected, err = loadBatch.loadengine.GetRejected(loadBatch.startTime, loadBatch.endTime)
	if err != nil {
		err = util.ErrWrap(err, "failed to get reject rows number")
		return
	}
	err = loadBatch.commit()
	return
}

func (loadBatch *Batch) GetInsertedRows() int64 {
	return loadBatch.rowsInserted
}

// GetRejectedRows returns rejected row number of a batch.
func (loadBatch *Batch) GetRejectedRows() int64 {
	return loadBatch.rowsRejected
}

func (loadBatch *Batch) commit() (err error) {
	err = loadBatch.loadengine.Commit()
	loadBatch.batchNum++
	return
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
