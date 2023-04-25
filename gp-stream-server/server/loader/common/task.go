package common

import (
	"context"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

type BatchTask struct {
	lastBatch     int64
	BatchSQL      string
	BatchInterval int64
	dbconn        db.GPDBConnection
}

func NewBatchTask(batchSQL string, batchInterval int64, dbconn db.GPDBConnection) *BatchTask {
	return &BatchTask{
		lastBatch:     -1,
		BatchSQL:      batchSQL,
		BatchInterval: batchInterval,
		dbconn:        dbconn,
	}
}

func (batchTask *BatchTask) NoTaskToDo() bool {
	return batchTask.BatchSQL == "" || batchTask.BatchInterval == 0
}

func (batchTask *BatchTask) ExecuteTaskOnBatchInterval(ctx context.Context, batchNum int64) (err error) {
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

	err = batchTask.ExecuteTask(ctx, batchNum)
	return
}

func (batchTask *BatchTask) ExecuteTask(ctx context.Context, batchNum int64) (err error) {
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

	logger := services.ContextEffectiveLogger(ctx)
	logger.Debugf("Start to execute task: %s for batches from %d to %d, %v", batchTask.BatchSQL, startBatch, endBatch, now)

	err = batchTask.dbconn.Begin()
	if err != nil {
		return
	}

	defer func() {
		if err != nil {
			// No way to handle rollback error
			if e := batchTask.dbconn.Rollback(); e != nil {
				logger.Debugf("failed to rollback. %v+", e)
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

	logger.Debugf("Finish task for batches from %d to %d, %v", startBatch, endBatch, now)
	//update the lastBatch in the batchTask
	batchTask.lastBatch = batchNum
	return
}
