package flow

import (
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/format"
)

var _ = Describe("metrics test", func() {
	It("throttle metric test", func() {
		metric := NewThrottleMetric(10)
		metric.AddQueueSize(10)
		metric.AddQueueSize(2)
		Expect(metric.String()).To(Equal("reader(0.000ms, packet: 0B) -> throttle(0.000ms, queue: 6/10)"))

		data := NewDefaultFlowData([]*format.FData{format.NewTestFData([]byte("abc"))})
		time.Sleep(2 * time.Millisecond)
		metric.AddReaderLatency(data)
		time.Sleep(1 * time.Millisecond)
		metric.AddReaderLatency(data)
		Expect(metric.String()).To(Equal("reader(1.500ms, packet: 3B) -> throttle(0.000ms, queue: 6/10)"))

		data = NewDefaultFlowData([]*format.FData{format.NewTestFData([]byte("abcef"))})
		time.Sleep(2 * time.Millisecond)
		metric.AddThrottleLatency(data)
		time.Sleep(1 * time.Millisecond)
		metric.AddThrottleLatency(data)
		Expect(metric.String()).To(Equal("reader(1.500ms, packet: 3B) -> throttle(1.500ms, queue: 6/10)"))

		metric.Reset()
		Expect(metric.String()).To(Equal("reader(0.000ms, packet: 0B) -> throttle(0.000ms, queue: 0/10)"))
	})
	It("batch metric test", func() {
		metric := NewBatchMetric()
		data := NewDefaultFlowData([]*format.FData{format.NewTestFData([]byte("abc"))})
		time.Sleep(2 * time.Millisecond)
		metric.Add(data)
		time.Sleep(1 * time.Millisecond)
		metric.Add(data)
		Expect(metric.bytes).To(Equal(uint64(6)))
		metric.Reset()
		Expect(metric.String()).To(Equal("batch(0.000ms, 0B, 0B/s)"))
	})
	It("gpfdist metric test", func() {
		metric := NewGpfdistMetric()
		data := NewDefaultFlowData([]*format.FData{format.NewTestFData([]byte("abc"))})
		time.Sleep(2 * time.Millisecond)
		metric.AddLatency(data)
		time.Sleep(1 * time.Millisecond)
		metric.AddLatency(data)
		metric.AddWaitUpstream(time.Millisecond)
		metric.AddWaitUpstream(5 * time.Millisecond)
		Expect(metric.String()).To(Equal("gpfdist(1.500ms, wait upstream: 3.000ms)"))
		metric.Reset()
		Expect(metric.String()).To(Equal("gpfdist(0.000ms, wait upstream: 0.000ms)"))
	})
})
