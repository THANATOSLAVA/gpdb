package controller

import (
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/greenplum-db/gpss/controller/db"
)

// Session manages a database connection.
type Session struct {
	ID   string
	conn db.GPDBConnection
	//DB   *sql.DB

	// StatusChannel is used to report error during INSERT query execution.
	// If any error avaiable then any operation of the same session must
	// stop and report error. A nil indicates the query is finished successfully.
	StatusChannel chan error

	// DataChannel is used to transfer binary data between write() and gpfdist server.
	DataChannel chan [][]byte

	busy       int32
	DataGroup  sync.WaitGroup
	QueryGroup sync.WaitGroup
	err        error
	// the operation type of this session
	operation    Operation
	extTableName string
	// Total data count transfered
	dataCount int64
	// Rows count that inserted or updated
	affectedRows int64
	// Record the start and end time to count the error count from external table
	operationStartTime int32
	operationEndTime   int32

	queryDone bool
}

func (s *Session) DB() *sql.DB {
	return s.conn.Connection().ConnPool[0].DB
}

// Prepare set the session to busy and prevent
// further prepare request. Create channels if
// session is currently idle.
func (s *Session) Prepare() bool {
	ret := atomic.CompareAndSwapInt32(&s.busy, 0, 1)
	if ret {
		s.StatusChannel = make(chan error, 32)
		s.DataChannel = make(chan [][]byte)
		s.dataCount = 0
		s.queryDone = false
	}
	return ret
}

// ClearDataChannel discard all data in data channel,
// and unblock all goroutines that write to it.
// If all data is cleared data group will be signaled.
func (s *Session) ClearDataChannelSafe() {
	c := make(chan int)
	go func() {
		s.DataGroup.Wait()
		c <- 0
	}()
	for {
		select {
		case <-s.DataChannel:
			continue
		case <-c:
			return
		}
	}
}

// ClearDataChannel discard all data in data channel,
// and unblock all goroutines that write to it.
func (s *Session) ClearDataChannel() {
	for {
		select {
		case <-s.DataChannel:
			continue
		default:
			return
		}
	}
}

// ClearStatusChannel save the last error from status
// channel, and return it.
func (s *Session) ClearStatusChannel() (err error) {
	for {
		select {
		case err = <-s.StatusChannel:
			continue
		default:
			return err
		}
	}
}

// Finish wait for all workers(write, insert, gpfdist),
// and cleans and close all channels.
// After finish the session is reset to idle and can
// be prepared again.
func (s *Session) Finish() (err error) {
	if atomic.LoadInt32(&s.busy) == 0 {
		return fmt.Errorf("Session isn't opened")
	}
	if s.err != nil {
		// If error occurs, just clear the data channel
		// unconditionally.
		s.ClearDataChannelSafe()
	} else {
		// Client could call close before GPDB starts loading.
		// If no error occurs, we wait for them before clearing
		// data channel.
		s.DataGroup.Wait()
		s.ClearDataChannel()
	}

	// close DataChannel to notify relavent gpfdist goroutines termination.
	close(s.DataChannel)

	// Wait for the insert query to stop, before clearing status channel.
	s.QueryGroup.Wait()

	if s.err != nil {
		err = s.err
	}
	// Get next msg from goroutine running INSERT query
	e := s.ClearStatusChannel()
	if e != nil {
		err = e
	}
	close(s.StatusChannel)
	atomic.StoreInt32(&s.busy, 0)
	return err
}
