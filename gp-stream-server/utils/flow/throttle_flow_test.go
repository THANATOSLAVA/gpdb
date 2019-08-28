package flow

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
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
		It("No producer put data into it, close it", func() {
			putFlow := NewThrottle("PutFlowTest")
			putFlow.Close()
		})

		It("Multile producers put data", func() {
			putFlow := NewThrottle("PutFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			var waitgroup sync.WaitGroup
			putFunction := func() {
				putFlow.Put(data)
				waitgroup.Done()
			}
			for i := 0; i < 5; i++ {
				waitgroup.Add(1)
				go putFunction()
			}
			for i := 0; i < 5; i++ {

				data := <-putFlow.dataChannel
				Expect(len(data.GetData())).To(Equal(2))
			}
			waitgroup.Wait()
			putFlow.Close()
		})

		It("No producer put data into it,  AbortPut", func() {
			putFlow := NewThrottle("PutFlowTest")
			putFlow.AbortPut()
			putFlow.Close()
		})

		It("First AbortPut,then Put data into it, Put should not be blocked,and nothing should be in channel", func() {
			putFlow := NewThrottle("PutFlowTest")
			putFlow.AbortPut()
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			putFlow.Put(data)
			channelHasData := false
			select {
			case <-putFlow.dataChannel:
				channelHasData = true
			default:
			}
			Expect(channelHasData).To(BeFalse())
			putFlow.Close()
		})

		It("Multiple producers, one Abort", func() {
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
			<-putFlow.dataChannel
			putFlow.AbortPut()
			waitgroup.Wait()
			putFlow.Close()
		})
	})

	Describe("GetFlow test", func() {
		It("Multiple producers get data from a channel", func() {
			putFlow := NewThrottle("GetFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			for i := 0; i < 5; i++ {
				go func() {
					putFlow.dataChannel <- data
				}()
			}
			for i := 0; i < 5; i++ {
				dataRead := putFlow.Get()
				Expect(len(dataRead.GetData())).To(Equal(2))
			}
			putFlow.Close()
		})

		It("Get data from a closed channel", func() {
			putFlow := NewThrottle("GetFlowTest")
			putFlow.Close()
			data := putFlow.Get()
			Expect(data).To(BeNil())
		})

		It("Abort Get", func() {
			putFlow := NewThrottle("GetFlowTest")
			var waitgroup sync.WaitGroup
			waitgroup.Add(1)
			go func() {
				putFlow.Get()
				waitgroup.Done()
			}()
			putFlow.AbortGet()
			waitgroup.Wait()
			putFlow.Close()
		})
		It("Abort Get when no consumers", func() {
			putFlow := NewThrottle("GetFlowTest")
			putFlow.AbortGet()
			putFlow.Close()
		})

		It("Abort Get before calling Get", func() {
			putFlow := NewThrottle("GetFlowTest")
			var waitgroup sync.WaitGroup
			waitgroup.Add(1)
			putFlow.AbortGet()
			go func() {
				putFlow.Get()
				waitgroup.Done()
			}()
			waitgroup.Wait()
			putFlow.Close()
		})

		It("Multiple consumers,AbortGet", func() {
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
			waitgroup.Wait()
			putFlow.Close()
		})

		It("First Get data, then AbortGet, then Get data once", func() {
			putFlow := NewThrottle("GetFlowTest")
			data := &KafkaFlowData{[][]byte{[]byte("abc"), []byte("def")}, 0, 0}
			//first Get data
			for i := 0; i < 5; i++ {
				go func() {
					putFlow.dataChannel <- data
				}()
			}
			var waitgroup sync.WaitGroup
			for i := 0; i < 10; i++ {
				waitgroup.Add(1)
				go func() {
					putFlow.Get()
					waitgroup.Done()
				}()
			}
			//AbortGet then call Reset, Reset must be called after all Get returning
			putFlow.AbortGet()
			waitgroup.Wait()
			putFlow.Reset()

			//call Get again
			for i := 0; i < 5; i++ {
				go func() {
					putFlow.dataChannel <- data
				}()
			}
			for i := 0; i < 5; i++ {
				dataRead := putFlow.Get()
				Expect(len(dataRead.GetData())).To(Equal(2))
			}
			putFlow.Close()
		})
	})

})
