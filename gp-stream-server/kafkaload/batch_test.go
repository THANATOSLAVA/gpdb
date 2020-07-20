package kafkaload

import (
	"context"
	"sync"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func getDuration(interval int64) time.Duration {
	return time.Duration(interval) * time.Millisecond
}

var _ = Describe("batch test", func() {
	var (
		jobID       = "testBatch"
		data        = &flow.KafkaFlowData{Data: []*format.FData{format.NewTestFData([]byte("abc")), format.NewTestFData([]byte("def"))}}
		lock        = sync.Mutex{}
		batchOption = &BatchOption{}
	)

	BeforeEach(func() {
		batchOption.Loadengine = nil
		batchOption.Batchsize = 0
		batchOption.HistoryStore = nil
		batchOption.BatchFlow = nil
	})

	Describe("Get function test", func() {
		//need to lock before getData
		Describe("Get data from batch", func() {

			It("Get data from closed channel", func() {
				flow := flow.NewThrottle(jobID, 10)
				batchOption.BatchFlow = flow
				batch := NewBatch(batchOption)
				flow.Close()
				var waitgroup sync.WaitGroup
				batch.batchController.start()
				for i := 0; i < 5; i++ {
					waitgroup.Add(1)
					//get data,need to process
					go func() {
						batch.getData()
						waitgroup.Done()
					}()
				}
				Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
				Expect(batch.batchController.rowNum).To(Equal(int64(0)))
			})

			It("Get data from closed channel, and interval is not 0", func() {
				flow := flow.NewThrottle(jobID, 10)
				batchOption.BatchFlow = flow
				batch := NewBatch(batchOption)
				flow.Close()
				var waitgroup sync.WaitGroup
				batch.batchController.start()
				for i := 0; i < 5; i++ {
					waitgroup.Add(1)
					//get data,need to process
					go func() {
						batch.getData()
						waitgroup.Done()
					}()
				}
				Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
				Expect(batch.batchController.rowNum).To(Equal(int64(0)))
			})

			It("no batchSize and interval", func() {
				flow := flow.NewThrottle(jobID, 10)
				batchOption.BatchFlow = flow
				batch := NewBatch(batchOption)
				var waitgroup sync.WaitGroup
				for i := 0; i < 5; i++ {
					flow.Put(data, context.Background())
				}
				batch.batchController.start()
				for i := 0; i < 5; i++ {
					waitgroup.Add(1)
					//get data,need to process
					go func() {
						lock.Lock()
						flowData := batch.getData()
						lock.Unlock()
						Expect(len(flowData.GetData())).To(Equal(2))
						waitgroup.Done()
					}()
				}
				Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
				Expect(batch.batchController.rowNum).To(Equal(int64(10)))
			})

			It("With batchSize", func() {
				flow := flow.NewThrottle(jobID, 10)
				batchOption.BatchFlow = flow
				batchOption.Batchsize = 4
				batch := NewBatch(batchOption)
				batch.batchController.start()
				Expect(batch.batchController.isEnd()).To(BeFalse())
				var waitgroup sync.WaitGroup
				for i := 0; i < 10; i++ {
					flow.Put(data, context.Background())
				}
				for i := 0; i < 2; i++ {
					//can get data
					batch.batchController.start()
					for i := 0; i < 5; i++ {
						waitgroup.Add(1)
						//get data,need to process
						go func() {
							lock.Lock()
							batch.getData()
							lock.Unlock()
							waitgroup.Done()
						}()
					}
					Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
					Expect(batch.batchController.isEnd()).To(BeTrue())
					Expect(batch.batchController.rowNum).To(Equal(int64(4)))
				}
			})

			It("With interval", func() {

				flow := flow.NewThrottle(jobID, 100)
				//10 is interval
				batchOption.BatchFlow = flow
				batchOption.Interval = getDuration(10)
				batch := NewBatch(batchOption)
				var waitgroup sync.WaitGroup
				for i := 0; i < 2; i++ {
					for i := 0; i < 2; i++ {
						flow.Put(data, context.Background())
					}
					batch.batchController.start()
					for i := 0; i < 5; i++ {
						waitgroup.Add(1)
						go func() {
							lock.Lock()
							batch.getData()
							lock.Unlock()
							waitgroup.Done()
						}()
					}
					Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
				}
			})
		})

		It("With batchSize and interval, reach batchSize", func() {

			flow := flow.NewThrottle(jobID, 100)
			batchOption.BatchFlow = flow
			batchOption.Batchsize = 4
			batchOption.Interval = getDuration(5000)
			batch := NewBatch(batchOption)
			var waitgroup sync.WaitGroup
			for i := 0; i < 100; i++ {
				flow.Put(data, context.Background())
			}
			for i := 0; i < 10; i++ {
				batch.batchController.start()
				for i := 0; i < 5; i++ {
					waitgroup.Add(1)
					go func() {
						lock.Lock()
						batch.getData()
						lock.Unlock()
						waitgroup.Done()
					}()
				}
				Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
				Expect(batch.batchController.rowNum).To(Equal(int64(4)))
			}
		})

		It("With batchSize and interval, reach timeout", func() {
			flow := flow.NewThrottle(jobID, 100)
			batchOption.BatchFlow = flow
			batchOption.Batchsize = 1000
			batchOption.Interval = getDuration(10)
			batch := NewBatch(batchOption)
			var waitgroup sync.WaitGroup
			for i := 0; i < 100; i++ {
				flow.Put(data, context.Background())
			}
			for i := 0; i < 10; i++ {
				batch.batchController.start()
				for i := 0; i < 5; i++ {
					waitgroup.Add(1)
					go func() {
						lock.Lock()
						batch.getData()
						lock.Unlock()
						waitgroup.Done()
					}()
				}
				Expect(testhelper.WaitDefaultTimeout(&waitgroup)).To(BeTrue())
			}
		})

	})
})
