package flow

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"sync"
	"testing"
)

func TestCommon(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Flow Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("throttle_flow_test", "")
})

var _ = Describe("throttle flow test", func() {
	Describe("PutFlow test", func() {
		It("No producer put data into it, AbortPut will not be blocked", func() {
			putFlow := NewThrottle("PutFlowTest")
			putFlow.AbortPut()
			putFlow.Close()
		})

		It("Multile producers put data", func() {
			putFlow := NewThrottle("PutFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Put(data)
					waitgroup.Done()
				}()
			}
			for i := 0; i < 5; i++ {
				data := <-putFlow.dataChannel
				Expect(len(data.GetData())).To(Equal(2))
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
		})

		It("First AbortPut, then Put data into it, Put should not be blocked, and nothing should be read from channel", func() {
			putFlow := NewThrottle("PutFlowTest")
			putFlow.AbortPut()
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			putSize := putFlow.Put(data)
			Expect(putSize).To(Equal(int64(0)))
			putFlow.Close()
			//check the data write into channel
			channelHasData := false
			select {
			case _, ok := <-putFlow.dataChannel:
				if ok {
					channelHasData = true
				}
			default:
			}
			Expect(channelHasData).To(BeFalse())
		})

		It("Multiple producers, one Abort", func() {
			putFlow := NewThrottle("PutFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			var waitgroup sync.WaitGroup
			for i := 0; i < 2; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Put(data)
					waitgroup.Done()
				}()
			}
			for i := 0; i < 2; i++ {
				data := <-putFlow.dataChannel
				Expect(data).NotTo(BeNil())
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.AbortPut()
			//After abort, no data should be put into channel
			for i := 0; i < 2; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Put(data)
					waitgroup.Done()
				}()
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
			//check the data write into channel
			for i := 0; i < 2; i++ {
				_, ok := <-putFlow.dataChannel
				Expect(ok).To(BeFalse())
			}
		})
	})

	Describe("GetFlow test", func() {
		It("Multiple producers get data from a channel", func() {
			putFlow := NewThrottle("GetFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.dataChannel <- data
					waitgroup.Done()
				}()
			}
			for i := 0; i < 5; i++ {
				dataRead := putFlow.Get()
				Expect(len(dataRead.GetData())).To(Equal(2))
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
		})

		It("Get data from a closed channel", func() {
			putFlow := NewThrottle("GetFlowTest")
			putFlow.Close()
			data := putFlow.Get()
			Expect(data).To(BeNil())
		})

		It("Get from a empty channel, Abort Get", func() {
			putFlow := NewThrottle("GetFlowTest")
			var waitgroup sync.WaitGroup
			waitgroup.Add(1)
			go func() {
				putFlow.Get()
				waitgroup.Done()
			}()
			putFlow.AbortGet()
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
		})
		It("Abort Get when no consumers, AbortGet will not be blocked", func() {
			putFlow := NewThrottle("GetFlowTest")
			putFlow.AbortGet()
			putFlow.Close()
		})

		It("Abort Get before calling Get, Get will not be blocked", func() {
			putFlow := NewThrottle("GetFlowTest")
			putFlow.AbortGet()
			data := putFlow.Get()
			Expect(data).To(BeNil())
			putFlow.Close()
		})

		It("Multiple consumers, AbortGet, Get will return", func() {
			putFlow := NewThrottle("GetFlowTest")
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Get()
					waitgroup.Done()
				}()
			}

			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			putFlow.dataChannel <- data
			putFlow.AbortGet()
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
		})

		It("First Get data, then AbortGet, then Get data again", func() {
			putFlow := NewThrottle("GetFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			//first Get data
			var waitgroup sync.WaitGroup
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.dataChannel <- data
					waitgroup.Done()
				}()
			}
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Get()
					waitgroup.Done()
				}()
			}
			//AbortGet then call Reset, Reset must be called after all Get returning
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.AbortGet()
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Get()
					waitgroup.Done()
				}()
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Reset()

			//put data into channel again
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.dataChannel <- data
					waitgroup.Done()
				}()
			}
			for i := 0; i < 5; i++ {
				dataRead := putFlow.Get()
				Expect(len(dataRead.GetData())).To(Equal(2))
			}
			Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			putFlow.Close()
		})
	})

})
