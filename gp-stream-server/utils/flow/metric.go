package flow

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/pivotal/gp-stream-server/utils/util"
)

// ThrottleMetric is a metric used for throttle node
type ThrottleMetric struct {
	readerLatencySum    uint64
	readerPacketSizeSum uint64
	readerPacketCount   uint64

	throttleLatencySum   uint64
	throttleLatencyCount uint64

	queueSizeSum   uint64
	queueSizeCount uint64
	queueCapacity  int
}

func (m *ThrottleMetric) Reset() {
	atomic.StoreUint64(&(m.readerLatencySum), 0)
	atomic.StoreUint64(&(m.readerPacketSizeSum), 0)
	atomic.StoreUint64(&(m.readerPacketCount), 0)
	atomic.StoreUint64(&(m.throttleLatencySum), 0)
	atomic.StoreUint64(&(m.throttleLatencyCount), 0)
	atomic.StoreUint64(&(m.queueSizeSum), 0)
}

func (m *ThrottleMetric) AddReaderLatency(fd FlowData) {
	var (
		old     = fd.UpdateTimestamp()
		latency = time.Duration(time.Now().UnixNano() - old).Milliseconds()
	)
	atomic.AddUint64(&(m.readerLatencySum), uint64(latency))
	atomic.AddUint64(&(m.readerPacketSizeSum), uint64(fd.TotalBytes()))
	atomic.AddUint64(&(m.readerPacketCount), 1)
}

func (m *ThrottleMetric) AddQueueSize(size int) {
	atomic.AddUint64(&(m.queueSizeSum), uint64(size))
	atomic.AddUint64(&(m.queueSizeCount), 1)
}

func (m *ThrottleMetric) AddThrottleLatency(fd FlowData) {
	var (
		old     = fd.UpdateTimestamp()
		latency = time.Duration(time.Now().UnixNano() - old).Milliseconds()
	)
	atomic.AddUint64(&(m.throttleLatencySum), uint64(latency))
	atomic.AddUint64(&(m.throttleLatencyCount), 1)
}

func (m *ThrottleMetric) String() string {
	var (
		readerLatencyAvg   float64
		packetSizeAvg      float64
		throttleLatencyAvg float64
		queueSizeAvg       uint64
	)
	if c := atomic.LoadUint64(&(m.readerPacketCount)); c != 0 {
		readerLatencyAvg = float64(atomic.LoadUint64(&(m.readerLatencySum))) / float64(c)
		packetSizeAvg = float64(atomic.LoadUint64(&(m.readerPacketSizeSum))) / float64(c)
	}
	if c := atomic.LoadUint64(&(m.throttleLatencyCount)); c != 0 {
		throttleLatencyAvg = float64(atomic.LoadUint64(&(m.throttleLatencySum))) / float64(c)
	}
	if c := atomic.LoadUint64(&(m.queueSizeCount)); c != 0 {
		queueSizeAvg = atomic.LoadUint64(&(m.queueSizeSum)) / c
	}
	return fmt.Sprintf("reader(%.3fms, packet: %s) -> throttle(%.3fms, queue: %d/%d)",
		readerLatencyAvg, util.ByteFormat(packetSizeAvg), throttleLatencyAvg, queueSizeAvg, m.queueCapacity)
}

func NewThrottleMetric(queueCapacity int) *ThrottleMetric {
	return &ThrottleMetric{queueCapacity: queueCapacity}
}

// BatchMetric is a metric used for batch node
type BatchMetric struct {
	sum   uint64
	count uint64
	bytes uint64
	start time.Time
}

func (m *BatchMetric) Reset() {
	m.sum = 0
	m.count = 0
	m.bytes = 0
	m.start = time.Now()
}

func (m *BatchMetric) Add(fd FlowData) {
	var (
		old     = fd.UpdateTimestamp()
		latency = time.Duration(time.Now().UnixNano() - old).Milliseconds()
		bytes   = fd.TotalBytes()
	)
	atomic.AddUint64(&(m.sum), uint64(latency))
	atomic.AddUint64(&(m.count), 1)
	atomic.AddUint64(&(m.bytes), uint64(bytes))
}

func (m *BatchMetric) String() string {
	var (
		avg   float64
		speed float64
	)
	if c := m.count; c != 0 {
		avg = float64(m.sum) / float64(c)
	}
	t := time.Since(m.start)
	speed = float64(m.bytes) / float64(t.Nanoseconds()) * 1e9
	return fmt.Sprintf("batch(%.3fms, %s, %s/s)",
		avg, util.ByteFormat(m.bytes), util.ByteFormat(speed))
}

func NewBatchMetric() *BatchMetric {
	return &BatchMetric{start: time.Now()}
}

// GpfdistMetric is a metric used for gpfdist node
type GpfdistMetric struct {
	// latency is used to statistic how long time does it take to send a flowData to gpdb segment via gpfdist protocol
	// after we get data from upstream(time wait on pulling from upstream is not included),
	// it is useful when gpfdist is slower than its upstream(reader,throttle,batch)
	latencySum   uint64
	latencyCount uint64

	// wait upstream is used to statistic how long time does it take to wait for data from upstream
	// it is useful when gpfdist is faster than its upstream(reader,throttle,batch)
	waitUpstreamSum   uint64
	waitUpstreamCount uint64
}

func (m *GpfdistMetric) Reset() {
	m.latencySum = 0
	m.latencyCount = 0
	m.waitUpstreamSum = 0
	m.waitUpstreamCount = 0
}

func (m *GpfdistMetric) AddLatency(fd FlowData) {
	var (
		old     = fd.UpdateTimestamp()
		latency = time.Duration(time.Now().UnixNano() - old).Milliseconds()
	)
	atomic.AddUint64(&(m.latencySum), uint64(latency))
	atomic.AddUint64(&(m.latencyCount), 1)
}

func (m *GpfdistMetric) AddWaitUpstream(d time.Duration) {
	atomic.AddUint64(&(m.waitUpstreamSum), uint64(d.Milliseconds()))
	atomic.AddUint64(&(m.waitUpstreamCount), 1)
}

func (m *GpfdistMetric) String() string {
	var (
		latencyAvg      float64
		waitUpstreamAvg float64
	)
	if c := m.latencyCount; c != 0 {
		latencyAvg = float64(m.latencySum) / float64(c)
	}
	if c := m.waitUpstreamCount; c != 0 {
		waitUpstreamAvg = float64(m.waitUpstreamSum) / float64(c)
	}
	return fmt.Sprintf("gpfdist(%.3fms, wait upstream: %.3fms)", latencyAvg, waitUpstreamAvg)
}

func NewGpfdistMetric() *GpfdistMetric {
	return &GpfdistMetric{}
}
