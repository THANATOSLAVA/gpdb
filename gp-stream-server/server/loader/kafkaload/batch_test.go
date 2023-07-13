package kafkaload

import (
	"context"
	"math/rand"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

var _ = Describe("batch test", func() {
	Describe("interval only", func() {
		var ctrl *gomock.Controller
		var gf *mock.MockGetFlow
		var b *Batch
		var r *rand.Rand
		BeforeEach(func() {
			r = rand.New(rand.NewSource(time.Now().UnixNano()))
			ctrl = gomock.NewController(T)
			gf = mock.NewMockGetFlow(ctrl)
			b = NewBatch(0, time.Second, 0, nil, gf)
		})
		AfterEach(func() {
			ctrl.Finish()
		})
		It("empty get flow", func() {
			gf.EXPECT().Get(context.Background()).Return(nil)
			ready, infoCh := b.Start()
			<-ready
			<-infoCh
			fd := b.Get(context.Background())
			Expect(fd).To(BeNil())
		})

		It("get first data from flow, should wait forever", func() {
			// First get from batch flow will wait forever to prevent batch commit repeatedly.
			expire := time.Second * 2
			expired := false
			gf.EXPECT().Get(context.Background()).DoAndReturn(func(ctx context.Context) flow.FlowData {
				select {
				case <-ctx.Done():
					// Batch interval here
				case <-time.After(expire):
					// timeout
					expired = true
				}
				return nil
			})
			ready, infoCh := b.Start()
			<-ready
			<-infoCh
			fd := b.Get(context.Background())
			Expect(fd).To(BeNil())
			Expect(expired).To(BeTrue())
		})

		It("get second data from flow, should wait for interval, process history", func() {
			expire := time.Second * 2
			expired := false
			fd := &KafkaFlowData{
				Offset: r.Int63(),
			}
			history := int64(0)
			b.processHistory = func(info KafkaDataInfo) {
				history = info.Offset
			}

			gf.EXPECT().Get(context.Background()).Return(fd)
			// Second time witha timeout context
			gf.EXPECT().Get(gomock.Any()).DoAndReturn(func(ctx context.Context) flow.FlowData {
				select {
				case <-ctx.Done():
					// Batch interval here
				case <-time.After(expire):
					// timeout
					expired = true
				}
				return nil
			})
			gf.EXPECT().IsDrained().Return(true)
			ready, infoCh := b.Start()
			<-ready
			<-infoCh
			Expect(b.Get(context.Background())).To(Equal(fd))
			Expect(b.Get(context.Background())).To(BeNil())
			Expect(expired).To(BeFalse())
			Expect(history).To(Equal(fd.Offset))
			Expect(b.IsDrained()).To(BeTrue())
		})

		It("get context done first", func() {
			expire := time.Second * 2
			c := make(chan bool)
			returned, retn := context.WithCancel(context.Background())
			gf.EXPECT().Get(context.Background()).DoAndReturn(func(ctx context.Context) flow.FlowData {
				select {
				case <-returned.Done():
					c <- true
				case <-time.After(expire):
					c <- false
				}
				close(c)
				return nil
			})
			ready, infoCh := b.Start()
			go func() { <-ready; <-infoCh }()
			ctx, fn := context.WithCancel(context.Background())
			fn()
			fd := b.Get(ctx) // Should return immediately
			retn()
			Expect(fd).To(BeNil())
			Expect(<-c).To(BeTrue())
		})
	})

	Describe("interval and idle timeout", func() {
		var ctrl *gomock.Controller
		var gf *mock.MockGetFlow
		var b *Batch
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			gf = mock.NewMockGetFlow(ctrl)
			b = NewBatch(0, time.Second, time.Second, nil, gf)
		})
		AfterEach(func() {
			ctrl.Finish()
		})

		It("idle batch timeout", func() {
			// First get from batch flow will wait for idle batch timeout.
			expire := time.Second * 2
			expired := false
			gf.EXPECT().Get(gomock.Any()).DoAndReturn(func(ctx context.Context) flow.FlowData {
				select {
				case <-ctx.Done():
					// Idle batch timeout here
				case <-time.After(expire):
					// timeout
					expired = true
				}
				return nil
			})
			ready, infoCh := b.Start()
			<-ready
			<-infoCh
			fd := b.Get(context.Background())
			Expect(fd).To(BeNil())
			Expect(expired).To(BeFalse())
		})
	})

	Describe("batch size and interval", func() {
		var ctrl *gomock.Controller
		var gf *mock.MockGetFlow
		var b *Batch
		BeforeEach(func() {
			ctrl = gomock.NewController(T)
			gf = mock.NewMockGetFlow(ctrl)
			b = NewBatch(5, time.Second, 0, nil, gf)
		})
		AfterEach(func() {
			ctrl.Finish()
		})

		It("reach batch size first", func() {
			expired := false
			pool := format.NewFPool()
			count := 10
			data := make([]*format.FData, count)
			for i := 0; i < count; i++ {
				data[i] = pool.Get()
			}
			fd := &KafkaFlowData{
				DefaultFlowData: flow.DefaultFlowData{Data: data},
			}
			history := int64(0)
			b.processHistory = func(info KafkaDataInfo) {
				history = info.Offset
			}

			gf.EXPECT().Get(context.Background()).Return(fd)
			gf.EXPECT().IsDrained().Return(true)
			ready, infoCh := b.Start()
			<-ready
			info := <-infoCh
			Expect(b.Get(context.Background())).To(Equal(fd))
			Expect(b.Get(context.Background())).To(BeNil())
			Expect(expired).To(BeFalse())
			Expect(history).To(Equal(fd.Offset))
			Expect(b.IsDrained()).To(BeTrue())
			Expect(b.rowNum).To(Equal(int64(len(data))))
			Expect(len(info.MessageSize)).To(Equal(count))
		})

		It("reach interval first", func() {
			expire := time.Second * 2
			expired := false
			pool := format.NewFPool()
			data := make([]*format.FData, 4)
			for i := 0; i < 4; i++ {
				data[i] = pool.Get()
			}
			fd := &KafkaFlowData{
				DefaultFlowData: flow.DefaultFlowData{Data: data},
				Aligned:         true,
			}

			gf.EXPECT().Get(context.Background()).Return(fd)
			// Second time with a timeout context
			gf.EXPECT().Get(gomock.Any()).DoAndReturn(func(ctx context.Context) flow.FlowData {
				select {
				case <-ctx.Done():
					// Batch interval here
				case <-time.After(expire):
					// timeout
					expired = true
				}
				return nil
			})
			ready, infoCh := b.Start()
			<-ready
			<-infoCh
			Expect(b.Get(context.Background())).To(Equal(fd))
			Expect(b.Get(context.Background())).To(BeNil())
			Expect(expired).To(BeFalse())
		})
	})
})
