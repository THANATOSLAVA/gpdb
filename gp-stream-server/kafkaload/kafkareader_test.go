package kafkaload

import (
	"fmt"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gomock "github.com/golang/mock/gomock"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/utils/flow"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

type UnexpectedEvent struct{}

func (c UnexpectedEvent) String() string {
	return ""
}

type MessageLengthMatcher struct {
	ExpectedLength int
}

func (m *MessageLengthMatcher) Matches(x interface{}) bool {
	msg, ok := x.([][]byte)
	if !ok {
		return false
	}

	return len(msg) == m.ExpectedLength
}

func (m *MessageLengthMatcher) String() string {
	return "Message Length Matcher"
}

var _ = Describe("kafkareader test", func() {
	var (
		ctrl *gomock.Controller
	)
	BeforeEach(func() {
		testhelper.SetupTestLogger()
		ctrl = gomock.NewController(T)
	})
	AfterEach(func() {
		ctrl.Finish()
	})

	Describe("test workerStartRead()", func() {
		It("when kafka.consumer.Poll() returns kafka.Error", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Kafka read worker %d got error", workerid)
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Return(kafka.Error{})

			flow := flow.NewThrottle(100, time.Duration(time.Second), 10)
			go worker.workerStartRead(flow, statusChan, false)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.consumer.Poll() timeout 10 times and returns kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			timeoutCnt := 10
			var workerid int32 = 5
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Times(timeoutCnt).Return(nil)
			consumer.EXPECT().Poll(timeout).Return(kafka.PartitionEOF{})

			flow := flow.NewThrottle(100, time.Duration(time.Second), 10)
			go worker.workerStartRead(flow, statusChan, true)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
				Expect(worker.countTimeout).To(Equal(timeoutCnt))
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.consumer.Poll() returns kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Return(kafka.PartitionEOF{})

			flow := flow.NewThrottle(100, time.Duration(time.Second), 10)
			go worker.workerStartRead(flow, statusChan, true)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.consumer.Poll() returns 500 messages and kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			kafkaMsgCount := 500
			kafkaMsg := "test message"
			granularity := 15
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Times(kafkaMsgCount).Return(&kafka.Message{Value: []byte(kafkaMsg)})
			consumer.EXPECT().Poll(timeout).Return(kafka.PartitionEOF{})

			// batch size should be bigger than message count
			flow := flow.NewThrottle(int64(kafkaMsgCount*2), 0, granularity)
			flow.Open()
			go func() {
				for {
					flow.Get()
				}
			}()

			go worker.workerStartRead(flow, statusChan, true)
			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
			case <-time.After(time.Second * 2):
				Fail("timeout")
			}
		})

		It("when kafka.consumer.Poll() returns unexpected event", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Kafka read worker %d got unexpected event", workerid)
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Return(UnexpectedEvent{})

			flow := flow.NewThrottle(100, time.Duration(time.Second), 10)
			go worker.workerStartRead(flow, statusChan, false)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.consumer.Poll() panic inside", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Panic in reader routine: %v", timeout)
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Do(
				func(c int) {
					panic(c)
				})

			flow := flow.NewThrottle(1000, 0, 10)

			go worker.workerStartRead(flow, statusChan, false)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})
	})

	Describe("test setPartition()", func() {
		It("when kafka.consumer.Unassign() returns error", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
			}
			consumer.EXPECT().Unassign().Return(errors.Errorf("error"))

			defer testhelper.ShouldPanicWithMessage("Failed to unassign read worker")
			worker.setPartition("testTopic", 0)
		})

		It("when kafka.consumer.Assign() returns error", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
			}
			consumer.EXPECT().Unassign().Return(nil)
			consumer.EXPECT().Assign(gomock.Any()).Return(errors.Errorf("error"))

			defer testhelper.ShouldPanicWithMessage("Failed to assign read worker")
			worker.setPartition("testTopic", 0)
		})
	})
	Describe("kafka reader IsClosed", func() {
		It("empty kafka reader", func() {
			reader := &KafkaReader{}
			isClosed := reader.IsClosed()
			Expect(isClosed).To(Equal(true))

		})
		It("kafka reader is not opened yet", func() {
			reader := &KafkaReader{
				Workers: make([]readWorker, 2),
			}
			isClosed := reader.IsClosed()
			Expect(isClosed).To(Equal(true))
		})

		It("kafka reader is opened", func() {
			reader := &KafkaReader{
				Workers: make([]readWorker, 2),
			}
			reader.Workers[0].opened = true
			isClosed := reader.IsClosed()
			Expect(isClosed).To(Equal(false))

		})
	})
	Describe("readWorker close", func() {

		It("readWorker ignores close call if the worker is already closed or not opened yet", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
				opened:   false,
			}
			worker.close()
			Expect(worker.opened).To(Equal(false))
		})
		It("readWorker's field opened to be false after closing", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
				opened:   true,
			}
			consumer.EXPECT().Close()
			worker.close()
			Expect(worker.opened).To(Equal(false))
		})
		It("readWorker will fail if the consumer failed ", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				id:       1,
				consumer: consumer,
				opened:   true,
			}
			consumer.EXPECT().Close().Return(errors.Errorf(""))
			defer testhelper.ShouldPanicWithMessage("Failed to close kafka reader 1")
			worker.close()
		})
	})
})
