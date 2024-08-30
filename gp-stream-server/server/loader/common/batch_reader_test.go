package common_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
)

var _ = Describe("batch reader test", func() {
	It("poll size reached", func() {
		ch := make(chan common.Message)
		go func() {
			for i := 0; i < 100; i++ {
				ch <- common.Message{Data: format.NewTestFData([]byte("a")), Partition: "s", Offset: int64(i)}
			}
			close(ch)
		}()
		time.Sleep(50 * time.Millisecond)
		reader := common.NewBatchReader(10, time.Second, ch)
		afterRead := func(message common.Message) {}
		count := 0
		for {
			messages, finished := reader.Read(context.Background(), afterRead)
			if finished {
				break
			}
			Expect(len(messages)).To(Equal(10))
			count += len(messages)
		}
		Expect(count).To(Equal(100))
	})

	It("poll timeout reached", func() {
		ch := make(chan common.Message, 100)
		go func() {
			for i := 0; i < 50; i++ {
				ch <- common.Message{Data: format.NewTestFData([]byte("a")), Partition: "s", Offset: int64(i)}
			}
			time.Sleep(100 * time.Millisecond)
			for i := 0; i < 50; i++ {
				ch <- common.Message{Data: format.NewTestFData([]byte("a")), Partition: "s", Offset: int64(i)}
			}
		}()
		reader := common.NewBatchReader(100, 50*time.Millisecond, ch)
		afterRead := func(message common.Message) {}
		messages, finished := reader.Read(context.Background(), afterRead)
		Expect(len(messages)).To(Equal(50))
		Expect(finished).To(BeFalse())
	})

	It("context done", func() {
		ch := make(chan common.Message)
		reader := common.NewBatchReader(10, time.Second, ch)
		afterRead := func(message common.Message) {}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, finished := reader.Read(ctx, afterRead)
		Expect(finished).To(BeTrue())
	})

	It("channel closed", func() {
		ch := make(chan common.Message)
		close(ch)
		reader := common.NewBatchReader(10, time.Second, ch)
		afterRead := func(message common.Message) {}
		_, finished := reader.Read(context.Background(), afterRead)
		Expect(finished).To(BeTrue())
	})
})
