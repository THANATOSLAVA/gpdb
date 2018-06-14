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
}

func (t *ThrottleImpl) GetGranularity() int {
	return t.Granularity
}

func (t *ThrottleImpl) GetRowAndElapse() (int64, int64) {
	return t.rowNum, t.elapsed
}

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

func (t *ThrottleImpl) Put(data [][]byte) int64 {
	t.dataChannel <- data
	return int64(len(data))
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
		select {
		case data, ok := <-t.dataChannel:
			// channel is closed
			if !ok {
				break
			}
			atomic.AddInt64(&t.rowNum, int64(len(data)))
			return data

		case <-time.After(timeLeft):
			break
		}
	}

	t.drained = true
	if t.elapsed == 0 {
		t.elapsed = int64(time.Since(t.startTime) / time.Millisecond)
	}
	return nil
}
