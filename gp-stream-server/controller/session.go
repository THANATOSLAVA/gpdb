package controller

import (
	"database/sql"
	"sync"
	"sync/atomic"
)

// Session manages a database connection.
type Session struct {
	ID string
	DB *sql.DB

	// StatusChannel is used to report error during INSERT query execution.
	// If any error avaiable then any operation of the same session must
	// stop and report error. A nil indicates the query is finished successfully.
	StatusChannel chan error

	// DataChannel is used to transfer binary data between write() and gpfdist server.
	DataChannel chan []byte

	busy       int32
	DataGroup  sync.WaitGroup
	QueryGroup sync.WaitGroup
}

// Prepare set the session to busy and prevent
// further prepare request. Create channels if
// session is currently idle.
func (s *Session) Prepare() bool {
	ret := atomic.CompareAndSwapInt32(&s.busy, 0, 1)
	if ret {
		s.StatusChannel = make(chan error, 32)
		s.DataChannel = make(chan []byte, 1024)
	}
	return ret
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

	s.DataGroup.Wait()
	s.ClearDataChannel()
	// close DataChannel to notify relavent gpfdist goroutines termination.
	close(s.DataChannel)

	// Wait for the insert query to stop, before clearing status channel.
	s.QueryGroup.Wait()
	// Get next msg from goroutine running INSERT query
	err = s.ClearStatusChannel()
	close(s.StatusChannel)
	atomic.StoreInt32(&s.busy, 0)
	return
}
