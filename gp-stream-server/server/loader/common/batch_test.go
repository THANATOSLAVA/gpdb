package common_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

type Counter struct {
	Count int
}

func (c *Counter) AfterSentToDownstream(data flow.FlowData) {
	c.Count++
}

type RowCounter struct {
	Count int
}

func (c *RowCounter) AfterSentToDownstream(data flow.FlowData) {
	c.Count += data.RowCount()
}

var _ = Describe("batch test", func() {
	It("batch task quit with interval exceeded", func() {
		upstream := flow.NewThrottle("test", 0)
		batch := common.NewBatch(20, time.Millisecond*200)
		go func() {
			time.Sleep(300 * time.Millisecond)
			upstream.Put(context.Background(), &flow.DefaultFlowData{})
		}()
		batch.LinkUpstream(upstream)
		ready := batch.Start(context.Background())
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
		go func() {
			for {
				if flowData := batch.Get(context.Background()); flowData == nil {
					return
				}
			}
		}()

		reason := batch.Wait()
		Expect(reason == common.BatchQuitReasonIntervalExceeded).To(BeTrue())
	})

	It("batch task quit with batch size exceeded", func() {
		upstream := flow.NewThrottle("test", 0)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		batch := common.NewBatch(20, time.Millisecond*200)
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < 30; i++ {
				if r := upstream.Put(ctx, flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
		}()
		batch.LinkUpstream(upstream)
		ready := batch.Start(context.Background())
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
		go func() {
			for {
				if flowData := batch.Get(context.Background()); flowData == nil {
					return
				}
			}
		}()
		reason := batch.Wait()
		cancel()
		Expect(reason == common.BatchQuitReasonBatchSizeExceeded).To(BeTrue())
	})

	It("batch task quit with upstream closed", func() {
		upstream := flow.NewThrottle("test", 0)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		batch := common.NewBatch(20, time.Millisecond*200)
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < 1; i++ {
				if r := upstream.Put(ctx, flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
			upstream.Close()
		}()
		batch.LinkUpstream(upstream)
		ready := batch.Start(context.Background())
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
		go func() {
			for {
				if flowData := batch.Get(context.Background()); flowData == nil {
					return
				}
			}
		}()
		reason := batch.Wait()
		cancel()
		Expect(reason).To(Equal(common.BatchQuitReasonUpstreamClosed))
		Expect(upstream.IsDrained()).To(BeTrue())
		Expect(batch.IsDrained()).To(BeTrue())
	})

	It("batch task quit with context canceled", func() {
		upstream := flow.NewThrottle("test", 0)
		batchSize := 100000
		batch := common.NewBatch(int64(batchSize), 1000000)
		produceDataCount := 200
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < produceDataCount; i++ {
				if r := upstream.Put(context.Background(), flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
		}()
		batch.LinkUpstream(upstream)
		counter := &Counter{}
		batch.AddListener(counter)
		batchCtx, cancel := context.WithCancel(context.Background())
		ready := batch.Start(batchCtx)
		_, ok := <-ready
		cancel()
		if !ok {
			// idle batch, return
			return
		}
		reason := batch.Wait()
		Expect(reason).To(Equal(common.BatchQuitReasonCanceled))
	})

	It("batch task data sent to downstream callback", func() {
		upstream := flow.NewThrottle("test", 0)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		batch := common.NewBatch(40, time.Millisecond*200)
		counter := &Counter{}
		batch.AddListener(counter)

		produceDataCount := 30
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < produceDataCount; i++ {
				if r := upstream.Put(ctx, flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
			upstream.Close()
		}()
		batch.LinkUpstream(upstream)
		ready := batch.Start(context.Background())
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
		go func() {
			for {
				if flowData := batch.Get(context.Background()); flowData == nil {
					return
				}
			}
		}()
		reason := batch.Wait()
		cancel()
		Expect(reason).To(Equal(common.BatchQuitReasonUpstreamClosed))
		Expect(counter.Count == produceDataCount).To(BeTrue())
	})

	It("batch task with interval 0", func() {
		upstream := flow.NewThrottle("test", 0)
		batchSize := 100
		batch := common.NewBatch(int64(batchSize), 0)
		produceDataCount := 200
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < produceDataCount; i++ {
				if r := upstream.Put(context.Background(), flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
		}()
		batch.LinkUpstream(upstream)
		counter := &Counter{}
		batch.AddListener(counter)
		ready := batch.Start(context.Background())
		_, ok := <-ready
		if !ok {
			// idle batch, return
			return
		}
		go func() {
			for {
				if flowData := batch.Get(context.Background()); flowData == nil {
					return
				}
			}
		}()
		reason := batch.Wait()
		Expect(reason == common.BatchQuitReasonBatchSizeExceeded).To(BeTrue())
		Expect(counter.Count == batchSize).To(BeTrue())
	})

	It("batch task data loss regression", func() {
		upstream := flow.NewThrottle("test", 0)
		batchSize := 10000
		batch := common.NewBatch(int64(batchSize), 5*time.Millisecond)
		produceDataCount := 100000
		go func() {
			data := make([]*format.FData, 1)
			for i := 0; i < produceDataCount; i++ {
				if r := upstream.Put(context.Background(), flow.NewDefaultFlowData(data)); r < 0 {
					return
				}
			}
			upstream.Close()
		}()
		batch.LinkUpstream(upstream)
		counter := &RowCounter{}
		batch.AddListener(counter)
		for !batch.IsDrained() {
			ready := batch.Start(context.Background())
			readDone := make(chan struct{})
			go func() {
				defer close(readDone)
				for {
					if flowData := batch.Get(context.Background()); flowData == nil {
						return
					}
				}
			}()
			_, ok := <-ready
			if !ok {
				// idle batch, return
				return
			}
			_ = batch.Wait()
			<-readDone
		}
		Expect(counter.Count).To(Equal(produceDataCount))
	})
})
