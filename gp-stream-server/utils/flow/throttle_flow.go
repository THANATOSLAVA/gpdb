package flow

import (
	"math"
	"sync/atomic"
	"time"
)

type ThrottleFlow interface {
	Flow

	Open()
	Destroy()
	AbortPut()
	GetGranularity() int
	GetRowAndElapse() (int64, int64)
}

func NewThrottle(batchsize int64, interval time.Duration, granularity int) ThrottleFlow {
	chanSize := 0
	if batchsize == 0 {
		batchsize = math.MaxInt64
	}

	if interval == 0 {
		interval = 1<<63 - 1
	}

	return &ThrottleImpl{
		BatchSize:   batchsize,
		Granularity: granularity,
		Interval:    interval,
		dataChannel: make(chan [][]byte, chanSize),
	}
}

type ThrottleImpl struct {
	BatchSize   int64
	Interval    time.Duration
	Granularity int

	dataChannel chan [][]byte
	rowsLeft    int64
	startTime   time.Time

	drained bool
	rowNum  int64
	elapsed int64
	closed  bool
}

func (t *ThrottleImpl) GetGranularity() int {
	return t.Granularity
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
	t.rowsLeft = t.BatchSize
	t.drained = false
	t.startTime = time.Time{}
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
	if t.startTime.IsZero() {
		t.startTime = time.Now()
	}

	if t.drained {
		return nil
	}

	rowsLeft := atomic.AddInt64(&t.rowsLeft, int64(-t.Granularity))
	timeLeft := t.Interval - time.Since(t.startTime)
	if rowsLeft >= 0 && timeLeft > 0 {
	Loop:
		for {
			select {
			case data, ok := <-t.dataChannel:
				// channel is closed
				if !ok {
					break Loop
				}
				atomic.AddInt64(&t.rowNum, int64(len(data)))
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
