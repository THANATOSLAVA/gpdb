package flow

import (
	"context"
	"sync"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	gpss "github.com/pivotal/gp-stream-server"
)

func TestCommon(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Flow Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameThrottleFlowTest})
	gpss.InitGlobalLogger(l)
})

var _ = Describe("throttle flow test", func() {
	Describe("PutFlow test", func() {
		It("Multile producers put data", func() {
			flow := NewThrottle("PutFlowTest", 0)
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					data := NewDefaultFlowData([]*format.FData{
						format.NewTestFData([]byte("abc")),
						format.NewTestFData([]byte("def")),
					})
					flow.Put(context.Background(), data)
					waitgroup.Done()
				}()
			}
			for i := 0; i < 5; i++ {
				data := <-flow.buffer
				Expect(data.RowCount()).To(Equal(2))
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			flow.Close()
		})

		It("First AbortPut,then Put data into it, Put should not be blocked,and nothing should be read from channel", func() {
			flow := NewThrottle("PutFlowTest", 0)
			ctx, abortFunc := context.WithCancel(context.Background())
			abortFunc()
			data := NewDefaultFlowData([]*format.FData{
				format.NewTestFData([]byte("abc")),
				format.NewTestFData([]byte("def")),
			})
			putSize := flow.Put(ctx, data)
			Expect(putSize).To(Equal(int64(-1)))
			flow.Close()
			//check the data write into channel
			channelHasData := false
			select {
			case _, ok := <-flow.buffer:
				if ok {
					channelHasData = true
				}
			default:
			}
			Expect(channelHasData).To(BeFalse())
		})

		It("Multiple producers, one Abort", func() {
			flow := NewThrottle("PutFlowTest", 0)
			ctx, abortFunc := context.WithCancel(context.Background())
			var waitgroup sync.WaitGroup
			for i := 0; i < 2; i++ {
				waitgroup.Add(1)
				go func() {
					data := NewDefaultFlowData([]*format.FData{
						format.NewTestFData([]byte("abc")),
						format.NewTestFData([]byte("def")),
					})
					flow.Put(ctx, data)
					waitgroup.Done()
				}()
			}
			for i := 0; i < 2; i++ {
				data := <-flow.buffer
				Expect(data).NotTo(BeNil())
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			abortFunc()
			//After abort, no data should be put into channel
			for i := 0; i < 2; i++ {
				waitgroup.Add(1)
				go func() {
					data := NewDefaultFlowData([]*format.FData{
						format.NewTestFData([]byte("abc")),
						format.NewTestFData([]byte("def")),
					})
					flow.Put(ctx, data)
					waitgroup.Done()
				}()
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			flow.Close()
			//check the data write into channel
			for i := 0; i < 2; i++ {
				_, ok := <-flow.buffer
				Expect(ok).To(BeFalse())
			}
		})
	})

	Describe("GetFlow Get test, no timeout", func() {
		It("Get data from a closed channel", func() {
			flow := NewThrottle("GetFlowTest", 0)
			flow.Close()
			data := flow.Get(context.Background())
			Expect(data).To(BeNil())
			Expect(flow.IsDrained()).To(BeTrue())
		})

		It("Multiple producers get data from a channel", func() {
			flow := NewThrottle("GetFlowTest", 5)
			data := NewDefaultFlowData([]*format.FData{
				format.NewTestFData([]byte("abc")),
				format.NewTestFData([]byte("def")),
			})
			for i := 0; i < 5; i++ {
				flow.buffer <- data
			}
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				dataRead := flow.Get(context.Background())
				Expect(dataRead.RowCount()).To(Equal(2))
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			flow.Close()
		})

	})

	Describe("GetFlow GetWithTimeout", func() {
		It("Multiple consumers, call abortGet, All consumers will return", func() {
			flow := NewThrottle("GetFlowTest", 0)
			ctx, abortFunc := context.WithCancel(context.Background())
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					flow.Get(ctx)
					waitgroup.Done()
				}()
			}
			abortFunc()
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			flow.Close()
		})

		It("Get data from a closed channel", func() {
			flow := NewThrottle("GetFlowTest", 0)
			flow.Close()
			data := flow.Get(context.Background())
			Expect(data).To(BeNil())
			Expect(flow.IsDrained()).To(BeTrue())
		})

		It("Get data with timeout", func() {
			flow := NewThrottle("GetFlowTest", 5)
			//first Get data
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				data := NewDefaultFlowData([]*format.FData{
					format.NewTestFData([]byte("abc")),
					format.NewTestFData([]byte("def")),
				})
				flow.buffer <- data
			}
			//timeoutCh := time.After(500 * time.Millisecond)
			// nolint
			ctx, _ := context.WithTimeout(context.Background(), 500*time.Millisecond)
			for i := 0; i < 10; i++ {
				waitgroup.Add(1)
				go func() {
					flow.Get(ctx)
					waitgroup.Done()
				}()
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			//get batch again
			//flow.Reset()
			//put data into channel again
			for i := 0; i < 5; i++ {
				data := NewDefaultFlowData([]*format.FData{
					format.NewTestFData([]byte("abc")),
					format.NewTestFData([]byte("def")),
				})
				flow.buffer <- data
			}

			flow.Close()
			//Get data after close channel
			// nolint
			ctx, _ = context.WithTimeout(context.Background(), 1*time.Second)
			//read data after colsing the channel, but there still are data in channel
			for i := 0; i < 10; i++ {
				waitgroup.Add(1)
				go func() {
					flow.Get(ctx)
					waitgroup.Done()
				}()
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			Expect(flow.IsDrained()).To(BeTrue())
		})
	})

	Describe("Multi Safety Close", func() {
		It("invoke close twice, no panic happened", func() {
			flow := NewThrottle("GetFlowTest", 0)
			Expect(flow.closed).To(BeFalse())
			flow.Close()
			Expect(flow.closed).To(BeTrue())
			flow.Close()
			Expect(flow.closed).To(BeTrue())
		})
	})

})
