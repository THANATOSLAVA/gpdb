package kafkaload

import (
	"fmt"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gomock "github.com/golang/mock/gomock"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

type UnexpectedEvent struct{}

func (c UnexpectedEvent) String() string {
	return ""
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
		It("when kafka.comsumer.Poll() returns kafka.Error", func() {
			dataChan := make(chan []byte)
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

			go worker.workerStartRead(dataChan, statusChan)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.comsumer.Poll() timeout 10 times and returns kafka.PartitionEOF", func() {
			dataChan := make(chan []byte)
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

			go worker.workerStartRead(dataChan, statusChan)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
				Expect(worker.countTimeout).To(Equal(timeoutCnt))
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.comsumer.Poll() returns kafka.PartitionEOF", func() {
			dataChan := make(chan []byte)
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

			go worker.workerStartRead(dataChan, statusChan)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.comsumer.Poll() returns 500 messages and kafka.OffsetsCommitted and kafka.PartitionEOF", func() {
			dataChan := make(chan []byte)
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			kafkaMsgCount := 500
			kafkaMsg := "test message"
			expectKafkaMsg := "test message\n"
			worker := &readWorker{
				consumer:    consumer,
				id:          workerid,
				partitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
			}
			consumer.EXPECT().Poll(timeout).Times(kafkaMsgCount).Return(&kafka.Message{Value: []byte(kafkaMsg)})
			consumer.EXPECT().Poll(timeout).Return(kafka.OffsetsCommitted{})
			consumer.EXPECT().Poll(timeout).Return(kafka.PartitionEOF{})

			go worker.workerStartRead(dataChan, statusChan)

			msgCount := 0
		CheckLoop:
			for {
				select {
				case m := <-dataChan:
					Expect(string(m)).To(Equal(expectKafkaMsg))
					msgCount++
				case s := <-statusChan:
					Expect(s.id).To(Equal(workerid))
					Expect(s.err).To(BeNil())
					Expect(msgCount).To(Equal(kafkaMsgCount))
					break CheckLoop
				case <-time.After(time.Second):
					Fail("Timeout")
				}
			}
		})

		It("when kafka.comsumer.Poll() returns unexpected event", func() {
			dataChan := make(chan []byte)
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

			go worker.workerStartRead(dataChan, statusChan)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("when kafka.comsumer.Poll() panic inside", func() {
			dataChan := make(chan []byte)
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

			go worker.workerStartRead(dataChan, statusChan)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				fmt.Println(s.err)
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})
	})

	Describe("test setPartition()", func() {
		It("when kafka.comsumer.Unassign() returns error", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
			}
			consumer.EXPECT().Unassign().Return(errors.Errorf("error"))

			defer testhelper.ShouldPanicWithMessage("Failed to unassign read worker")
			worker.setPartition("testTopic", 0)
		})

		It("when kafka.comsumer.Assign() returns error", func() {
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

	Describe("test close()", func() {
		It("close called", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &readWorker{
				consumer: consumer,
			}

			consumer.EXPECT().Close()
			worker.close()
		})
	})
})
