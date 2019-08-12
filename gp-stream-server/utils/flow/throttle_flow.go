package flow

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"math"
	"sync"
	"time"
)

type ThrottleFlow interface {
	Flow
	AbortPut()
}

func NewThrottle(batchsize int64, interval time.Duration, consumerID string) ThrottleFlow {
	if batchsize == 0 {
		batchsize = math.MaxInt64
	}

	if interval == 0 {
		interval = math.MaxInt64
	}

	return &ThrottleImpl{
		BatchSize:     batchsize,
		Interval:      interval,
		dataChannel:   make(chan [][]byte),
		finishChannel: make(chan bool, 1),
		consumer:      consumerID,
	}
}

type ThrottleImpl struct {
	BatchSize int64
	Interval  time.Duration
	consumer  string

	dataChannel chan [][]byte
	startTime   time.Time

	drained       bool
	rowNum        int64
	elapsed       int64
	finishChannel chan bool
	getlock       sync.Mutex
}

// Don't set t.closed to false here. Otherwise the flag
// may be reset right after a SIGINT signal is recieved.
// How to reproduce:
// 1. Main goroutine execute gplog.Info("Start batch %d", batchNum)
// 2. Recieve SIGINT, t.close->true
// 3. Main goroutine call job.StartBatch()
// t.close is reset to false, and gpkafka won't exit.
func (t *ThrottleImpl) Open() {
	t.drained = false
	t.startTime = time.Now()
	t.elapsed = 0
	t.rowNum = 0
}

func (t *ThrottleImpl) Close() {
	close(t.dataChannel)
	gplog.Debug("Channel %s is closed", t.consumer)
}

func (t *ThrottleImpl) AbortPut() {
	select {
	case t.finishChannel <- true:
	default:
		return
	}
}

//Need to use flag t.closed. Because there are several
// readers will call Put , but AbortPut can only be called
//once.
func (t *ThrottleImpl) Put(data [][]byte) int64 {
	select {
	case t.dataChannel <- data:
		return int64(len(data))
	case <-t.finishChannel:
		t.AbortPut()
	}
	return 0
}

func (t *ThrottleImpl) Get() [][]byte {
	t.getlock.Lock()
	defer t.getlock.Unlock()

	if t.drained {
		return nil
	}

	timeLeft := t.Interval - time.Since(t.startTime)

	if timeLeft > 0 || t.rowNum == 0 {
	Loop:
		for {
			select {
			case data, ok := <-t.dataChannel:
				// channel is closed
				if !ok {
					gplog.Debug("Channel %s is closed, can't get data from it any more", t.consumer)
					break Loop
				}

				t.rowNum += int64(len(data))
				if t.rowNum >= t.BatchSize {
					t.drained = true
					t.elapsed = int64(time.Since(t.startTime) / time.Millisecond)
				}

				return data

			case <-time.After(timeLeft):
				if t.rowNum == 0 {
					gplog.Info("%s is waiting data", t.consumer)
					timeLeft = t.Interval
					continue
				}
				break Loop
			}
		}
	}

	t.drained = true
	if t.elapsed == 0 {
		t.elapsed = int64(time.Since(t.startTime) / time.Millisecond)
	}
	return nil
}
