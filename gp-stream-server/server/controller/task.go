package controller

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pkg/errors"
)

type LoadTask struct {
	// DataFlow is used to transfer binary data between write() and gpfdist server.
	DataFlow *flow.ChannelFlow

	QueryGroup sync.WaitGroup
	lock       sync.Mutex
	err        error

	taskOpened   bool
	queryStarted bool

	extTableName string

	// Total data count transfered
	dataCount int64
	// Rows count that inserted or updated
	affectedRows int64
	// Record the start and end time to count the error count from external table
	operationStartTime int32
	operationEndTime   int32
}

func NewTask() *LoadTask {
	return &LoadTask{
		DataFlow:     nil,
		err:          nil,
		extTableName: "",
		taskOpened:   false,
		queryStarted: false,
	}
}

func (t *LoadTask) SetExtTable(exttableName string) {
	t.extTableName = exttableName
}

func (t *LoadTask) GetExtTable() string {
	return t.extTableName
}

func (t *LoadTask) QueryFinished() bool {
	return !t.queryStarted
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
	t.QueryGroup.Add(1)
	t.operationStartTime = int32(time.Now().Unix())
	return nil
}

func (t *LoadTask) EndQuery(err error) {
	if !t.taskOpened || !t.queryStarted {
		return
	}

	if err != nil {
		t.err = err
	}

	t.queryStarted = false
	t.QueryGroup.Done()
	t.operationEndTime = int32(time.Now().Unix() + 1)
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
	if rowsSent > 0 {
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
	t.taskOpened = true
	t.DataFlow = flow.NewChannel(time.Second)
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
	t.DataFlow.Close()

	// Wait for the insert query to stop
	t.QueryGroup.Wait()

	t.taskOpened = false
	return t.err
}
