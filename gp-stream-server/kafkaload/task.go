package kafkaload

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

const maxBatchNum = uint64(18446744073709551615)

type BatchTask struct {
	lastBatch     uint64
	BatchSQL      string
	BatchInterval uint64
	dbconn        db.GPDBConnection
}

func NewBatchTask(config *kafkaconfig.Config, initBatch uint64, dbconn db.GPDBConnection) *BatchTask {
	return &BatchTask{
		lastBatch:     initBatch - 1,
		BatchSQL:      config.Kafka.Task.BatchSQL,
		BatchInterval: config.Kafka.Task.BatchInterval,
		dbconn:        dbconn,
	}
}

func (batchTask *BatchTask) NoTaskToDo() bool {
	return batchTask.BatchSQL == "" || batchTask.BatchInterval == 0
}

func (batchTask *BatchTask) ExecuteTaskOnBatchInterval(batchNum uint64) {
	if batchTask.NoTaskToDo() {
		return
	}
	lastBatch := batchTask.lastBatch
	if lastBatch == batchNum {
		return
	}
	if batchNum > lastBatch && (batchNum-lastBatch)%batchTask.BatchInterval != 0 {
		return
	}
	//batchNum overflow
	if batchNum < lastBatch && (maxBatchNum-lastBatch+batchNum+1)%batchTask.BatchInterval != 0 {
		return
	}
	batchTask.ExecuteTask(batchNum)
}

func (batchTask *BatchTask) ExecuteTask(batchNum uint64) {

	if batchTask.NoTaskToDo() {
		return
	}
	startBatch := batchTask.lastBatch + 1
	endBatch := batchNum
	//record start time
	gplog.Debug("Start to execute task: %s for batches from %d to %d, %v", batchTask.BatchSQL, startBatch, endBatch, GetDBTime(batchTask.dbconn))
	batchTask.dbconn.Connection().MustBegin()
	_, err := batchTask.dbconn.ExecuteSQL(batchTask.BatchSQL)
	if err != nil {
		batchTask.dbconn.Connection().MustRollback()
		gplog.Fatal(err, fmt.Sprintf("Failed to execute task:%s for batches from %d to %d", batchTask.BatchSQL, startBatch, endBatch))
		return
	}

	batchTask.dbconn.Connection().MustCommit()
	gplog.Debug("Finish task for batches from %d to %d, %v", startBatch, endBatch, GetDBTime(batchTask.dbconn))
	//update the lastBatch in the batchTask
	batchTask.lastBatch = batchNum
}
