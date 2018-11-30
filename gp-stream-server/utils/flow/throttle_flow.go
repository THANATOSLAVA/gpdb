package flow

import (
	"math"
	"sync"
	"time"
)

type ThrottleFlow interface {
	Flow

	Open()
	Destroy()
	AbortPut()
	GetRowAndElapse() (int64, int64)
}

func NewThrottle(batchsize int64, interval time.Duration) ThrottleFlow {
	if batchsize == 0 {
		batchsize = math.MaxInt64
	}

	if interval == 0 {
		interval = math.MaxInt64
	}

	return &ThrottleImpl{
		BatchSize:   batchsize,
		Interval:    interval,
		dataChannel: make(chan [][]byte),
	}
}

type ThrottleImpl struct {
	BatchSize int64
	Interval  time.Duration

	dataChannel chan [][]byte
	startTime   time.Time

	drained bool
	rowNum  int64
	elapsed int64
	closed  bool
	getlock sync.Mutex
}

func (t *ThrottleImpl) GetRowAndElapse() (int64, int64) {
	return t.rowNum, t.elapsed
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

func (t *ThrottleImpl) Destroy() {
	close(t.dataChannel)
}

func (t *ThrottleImpl) AbortPut() {
	t.closed = true
}

func (t *ThrottleImpl) Put(data [][]byte) int64 {
	for !t.closed {
		select {
		case t.dataChannel <- data:
			return int64(len(data))
		case <-time.After(time.Second):
			continue
		}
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
