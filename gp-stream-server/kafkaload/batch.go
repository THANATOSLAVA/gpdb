package kafkaload

import (
	"math"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

type Batch struct {
	engine       *ExternalTableEngine
	rowsInserted int64
	startTime    string
	endTime      string
	batchNum     uint64
	batchFlow    flow.GetFlow

	//for batch flow
	BatchSize     int64
	Interval      time.Duration
	drained       bool
	rowNum        int64
	getLock       sync.Mutex
	cancelTimerCh chan bool

	//metadata store
	historyStore HistoryStore
}

func NewBatch(engine *ExternalTableEngine, batchsize int64,
	interval time.Duration, historyStore HistoryStore) *Batch {

	if batchsize == 0 {
		batchsize = math.MaxInt64
	}

	if interval == 0 {
		interval = math.MaxInt64
	}
	batch := &Batch{
		engine:        engine,
		batchNum:      uint64(0),
		BatchSize:     batchsize,
		Interval:      interval,
		cancelTimerCh: make(chan bool),
		historyStore:  historyStore,
	}
	return batch
}

func (loadBatch *Batch) SetFlow(Flow flow.GetFlow) {
	loadBatch.batchFlow = Flow

}
func (loadBatch *Batch) resetBatch() {
	loadBatch.rowsInserted = 0
	loadBatch.startTime = ""
	loadBatch.endTime = ""

	loadBatch.drained = false
	loadBatch.rowNum = 0
	loadBatch.historyStore.Reset()
	loadBatch.batchFlow.Reset()
}

func (loadBatch *Batch) Run() {
	loadBatch.resetBatch()
	gplog.Debug("Start batch %d", loadBatch.batchNum)
	//start batch timer before loading data into gpdb
	go loadBatch.batchTimer()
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
	now, err := loadBatch.engine.conn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch start time from DB")
	loadBatch.startTime = now

	loadBatch.rowsInserted = loadBatch.engine.Execute()
	now, err = loadBatch.engine.conn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch end time from DB")
	loadBatch.endTime = now

	loadBatch.historyStore.SaveHistory(loadBatch.startTime, loadBatch.endTime)
	loadBatch.commit()
	panicked = false
	loadBatch.Clean()
}

func (loadBatch *Batch) GetInsertedRows() int64 {
	return loadBatch.rowsInserted
}

func (loadBatch *Batch) commit() {
	loadBatch.engine.Commit()
	loadBatch.batchNum++
}

func (loadBatch *Batch) Clean() {
	loadBatch.cancelBatchTimer()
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
func (loadBatch *Batch) Get() flow.FlowData {
	loadBatch.getLock.Lock()
	defer loadBatch.getLock.Unlock()
	if loadBatch.drained {
		return nil
	}
	flowData := loadBatch.batchFlow.Get()
	if flowData == nil {
		//channel is closed
		loadBatch.drained = true
		return nil
	}
	loadBatch.rowNum += int64(len(flowData.GetData()))
	if loadBatch.rowNum >= loadBatch.BatchSize {
		loadBatch.drained = true
	}

	loadBatch.historyStore.ProcessMetadata(flowData)
	return flowData
}

//*********** Batch timer *****************
// can be extracted as a plugin:timer_batch
func (loadBatch *Batch) batchTimer() {

	timeLeft := loadBatch.Interval

	if timeLeft > 0 || loadBatch.rowNum == 0 {
		for {
			select {
			case <-time.After(timeLeft):
				if loadBatch.rowNum == 0 {
					continue
				}
			case <-loadBatch.cancelTimerCh:
			}
			break
		}
	}
	loadBatch.batchFlow.AbortGet()
}

func (loadBatch *Batch) cancelBatchTimer() {
	select {
	case loadBatch.cancelTimerCh <- true:
	default:
		return
	}
}

//does not support Abort batch now
func (loadBatch *Batch) AbortGet() {
	return
}
func (loadBatch *Batch) Reset() {
	return
}
