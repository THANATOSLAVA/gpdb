package controller

import (
	"sync"
	"sync/atomic"

	"github.com/pivotal/gp-stream-server/common/jobconfig/dataconfig"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pkg/errors"
)

type LoadTask struct {
	QueryGroup sync.WaitGroup
	lock       sync.Mutex
	err        error

	taskOpened   bool
	queryStarted bool
	queryAborted bool

	extTableName string
	postSQL      string
	// Total data count transfered
	dataCount int64
	// Rows count that inserted or updated
	affectedRows int64
	// Record the start and end time to count the error count from external table
	operationStartTime string
	operationEndTime   string

	conn       db.GPDBConnection
	dataFlow   *flow.ChannelFlow
	config     *dataconfig.Config
	loadEngine engine.LoadEngine
	formatter  format.Container
}

func NewTask() *LoadTask {
	return &LoadTask{
		err:          nil,
		extTableName: "",
		taskOpened:   false,
		queryStarted: false,
		queryAborted: false,
		dataFlow:     flow.NewChannel(),
	}
}

func (t *LoadTask) SetDBConn(conn db.GPDBConnection) {
	t.conn = conn
}

func (t *LoadTask) GetExtTable() string {
	//external table name is EngineUniqueID
	if t.loadEngine != nil {
		return t.loadEngine.GetEngineUniqueID()
	} else {
		return ""
	}
}

func (t *LoadTask) SetConfig(conf *dataconfig.Config) {
	t.config = conf
}

func (t *LoadTask) QueryFinished() bool {
	return !t.queryStarted
}

func (t *LoadTask) AbortQuery() {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.queryAborted = true
	t.dataCount = 0
	t.affectedRows = 0
}

func (t *LoadTask) QueryAborted() bool {
	return t.queryAborted
}

func (t *LoadTask) StartQuery() error {
	t.lock.Lock()
	defer t.lock.Unlock()

	if !t.taskOpened {
		return errors.Errorf("Need to open a load task before start query")
	}

	if t.queryStarted {
		return errors.Errorf("Query already started")
	}

	t.queryStarted = true
	t.queryAborted = false
	t.QueryGroup.Add(1)
	now, err := t.conn.GetDBTime()
	t.operationStartTime = now
	return err
}

func (t *LoadTask) EndQuery(err error) {
	if !t.taskOpened || !t.queryStarted {
		return
	}

	if err != nil {
		t.err = err
	}

	now, _ := t.conn.GetDBTime()
	t.operationEndTime = now
	t.queryStarted = false
	t.QueryGroup.Done()
}

func (t *LoadTask) StartWriter() error {
	t.lock.Lock()
	defer t.lock.Unlock()

	if !t.taskOpened {
		return errors.Errorf("Need to open a load task before write")
	}

	t.QueryGroup.Add(1)
	return nil
}

func (t *LoadTask) EndWriter(rowsSent int64) error {
	t.lock.Lock()
	defer t.lock.Unlock()

	if rowsSent > 0 && !t.queryAborted {
		atomic.AddInt64(&t.dataCount, rowsSent)
	}

	t.QueryGroup.Done()
	return nil
}

func (t *LoadTask) Open() error {
	t.lock.Lock()
	defer t.lock.Unlock()
	if t.taskOpened {
		return errors.Errorf("Load task is already opened")
	}
	t.dataFlow.Open()

	t.dataCount = 0
	t.taskOpened = true
	return nil
}

// Finish wait for all workers(write, insert, gpfdist),
// and cleans and close all channels.
// After finish the session is reset to idle and can
// be prepared again.
func (t *LoadTask) Close() error {
	t.lock.Lock()
	defer t.lock.Unlock()

	if !t.taskOpened {
		return errors.Errorf("Need open load task before close")
	}
	// close DataFlow to notify relavent gpfdist goroutines termination.
	t.dataFlow.Close()

	// Wait for the insert query to stop
	t.QueryGroup.Wait()

	t.taskOpened = false
	return t.err
}
