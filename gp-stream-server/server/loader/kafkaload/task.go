package kafkaload

import (
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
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
		BatchSQL:      config.Task.BatchSQL,
		BatchInterval: config.Task.BatchInterval,
		dbconn:        dbconn,
	}
}

func (batchTask *BatchTask) NoTaskToDo() bool {
	return batchTask.BatchSQL == "" || batchTask.BatchInterval == 0
}

func (batchTask *BatchTask) ExecuteTaskOnBatchInterval(batchNum uint64) (err error) {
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
	err = batchTask.ExecuteTask(batchNum)
	return
}

func (batchTask *BatchTask) ExecuteTask(batchNum uint64) (err error) {
	if batchTask.NoTaskToDo() {
		return
	}

	if batchNum == batchTask.lastBatch {
		return
	}

	startBatch := batchTask.lastBatch + 1
	endBatch := batchNum
	//record start time

	now, err := batchTask.dbconn.GetDBTime()
	if err != nil {
		return
	}

	gpss.Glogger.Debugf("Start to execute task: %s for batches from %d to %d, %v", batchTask.BatchSQL, startBatch, endBatch, now)

	err = batchTask.dbconn.Begin()
	if err != nil {
		return
	}

	defer func() {
		if err != nil {
			// No way to handle rollback error
			if e := batchTask.dbconn.Rollback(); e != nil {
				gpss.Glogger.Debugf("failed to rollback. %v+", e)
			}
		}
	}()

	_, err = batchTask.dbconn.Exec(batchTask.BatchSQL)
	if err != nil {
		err = util.ErrWrapf(err, "Failed to execute task: %s for batches from %d to %d", batchTask.BatchSQL, startBatch, endBatch)
		return
	}

	// Assume db will rollback if commit fails
	err = batchTask.dbconn.Commit()
	if err != nil {
		return
	}

	now, err = batchTask.dbconn.GetDBTime()
	if err != nil {
		return
	}

	gpss.Glogger.Debugf("Finish task for batches from %d to %d, %v", startBatch, endBatch, now)
	//update the lastBatch in the batchTask
	batchTask.lastBatch = batchNum
	return
}
