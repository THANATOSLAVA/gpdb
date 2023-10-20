package db

import (
	"context"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/util"
)

type PrepareTeardownTask struct {
	PrepareSQL  string
	TeardownSQL string
	dbconn      GPDBConnection
}

type PrepareTeardownTaskType int

const (
	PREPARE_TASK PrepareTeardownTaskType = iota
	TEARDOWN_TASK
)

func NewPrepareTeardownTask(pre_sql string, teardown_sql string, dbconn GPDBConnection) *PrepareTeardownTask {
	return &PrepareTeardownTask{
		PrepareSQL:  pre_sql,
		TeardownSQL: teardown_sql,
		dbconn:      dbconn,
	}
}

func (prepareTeardownTask *PrepareTeardownTask) NoPrepareTaskToDo() bool {
	return prepareTeardownTask.PrepareSQL == ""
}

func (prepareTeardownTask *PrepareTeardownTask) NoTeardownTaskToDo() bool {
	return prepareTeardownTask.TeardownSQL == ""
}

func (prepareTeardownTask *PrepareTeardownTask) ExecuteTask(ctx context.Context, taskType PrepareTeardownTaskType) (err error) {
	switch taskType {
	case PREPARE_TASK:
		if prepareTeardownTask.NoPrepareTaskToDo() {
			return
		}
	case TEARDOWN_TASK:
		if prepareTeardownTask.NoTeardownTaskToDo() {
			return
		}
	default:
		return
	}

	logger := services.ContextEffectiveLogger(ctx)

	if taskType == PREPARE_TASK {
		logger.Debugf("Start to execute prepare task: %s", prepareTeardownTask.PrepareSQL)
	} else {
		logger.Debugf("Start to execute teardown task: %s", prepareTeardownTask.TeardownSQL)
	}

	err = prepareTeardownTask.dbconn.Begin()
	if err != nil {
		return
	}

	defer func() {
		if err != nil {
			// No way to handle rollback error
			if e := prepareTeardownTask.dbconn.Rollback(); e != nil {
				logger.Debugf("failed to rollback. %v+", e)
			}
		}
	}()

	if taskType == PREPARE_TASK {
		_, err = prepareTeardownTask.dbconn.Exec(prepareTeardownTask.PrepareSQL)
		if err != nil {
			logger.Errorf("Failed to execute prepare task: %s, err:%v", prepareTeardownTask.PrepareSQL, err)
			err = util.ErrWrapf(err, "Failed to execute prepare task: %s", prepareTeardownTask.PrepareSQL)
			return
		}
	} else {
		_, err = prepareTeardownTask.dbconn.Exec(prepareTeardownTask.TeardownSQL)
		if err != nil {
			logger.Errorf("Failed to execute teardown task: %s, err:%v", prepareTeardownTask.TeardownSQL, err)
			err = util.ErrWrapf(err, "Failed to execute teardown task: %s", prepareTeardownTask.TeardownSQL)
			return
		}
	}

	// Assume db will rollback if commit fails
	err = prepareTeardownTask.dbconn.Commit()
	if err != nil {
		return
	}

	logger.Debugf("Finish prepare or teardown task")
	return
}
