package kafkaload

import (
	"context"
	"fmt"
	"strings"
	"time"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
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
		It("kafka.consumer.PollBatch() returns kafka.Error", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Kafka read worker %d got error", workerid)
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{stop: false},
			}
			consumer.EXPECT().PollBatch(timeout).Return([]kafka.Event{kafka.Error{}})
			consumer.EXPECT().Close()
			flow := flow.NewThrottle("test", 0)
			go worker.workerStartRead(flow, statusChan, format.DefaultFormat{})

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("kafka.consumer.PollBatch() timeout 10 times and returns kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			timeoutCnt := 10
			var workerid int32 = 5
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{
					stop:      false,
					QuitAtEOF: true,
				},
			}
			consumer.EXPECT().PollBatch(timeout).Times(timeoutCnt).Return(nil)
			consumer.EXPECT().PollBatch(timeout).Return([]kafka.Event{kafka.PartitionEOF{}})
			consumer.EXPECT().Close()

			flow := flow.NewThrottle("test", 0)
			go worker.workerStartRead(flow, statusChan, format.DefaultFormat{})

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
				Expect(worker.countTimeout).To(Equal(timeoutCnt))
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("kafka.consumer.PollBatch() returns kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{
					stop:      false,
					QuitAtEOF: true,
				},
			}
			consumer.EXPECT().PollBatch(timeout).Return([]kafka.Event{kafka.PartitionEOF{}})
			consumer.EXPECT().Close()

			flow := flow.NewThrottle("test", 0)
			go worker.workerStartRead(flow, statusChan, format.DefaultFormat{})

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("kafka.consumer.PollBatch() returns 500 messages and kafka.PartitionEOF", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			kafkaMsgCount := 500
			kafkaMsg := "test message"
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{
					stop:      false,
					QuitAtEOF: true,
					ctx:       context.Background(),
				},
			}

			msgs := make([]kafka.Event, kafkaMsgCount+1)
			for i := 0; i < kafkaMsgCount; i++ {
				msgs[i] = &kafka.Message{Value: []byte(kafkaMsg)}
			}

			msgs[kafkaMsgCount] = kafka.PartitionEOF{}
			consumer.EXPECT().PollBatch(timeout).Return(msgs)
			consumer.EXPECT().Close()

			// batch size should be bigger than message count
			getflow := flow.NewThrottle("test", 1)

			go worker.workerStartRead(getflow, statusChan, format.DefaultFormat{})
			select {
			case s := <-statusChan:
				fmt.Println(s)
				Expect(s.id).To(Equal(workerid))
				Expect(s.err).To(BeNil())
			case <-time.After(time.Second * 2):
				Fail("timeout")
			}
		})

		It("kafka.consumer.PollBatch() returns unexpected event", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Kafka read worker %d got unexpected event", workerid)
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{
					stop:      false,
					QuitAtEOF: true,
				},
			}
			consumer.EXPECT().PollBatch(timeout).Return([]kafka.Event{UnexpectedEvent{}})
			consumer.EXPECT().Close()

			flow := flow.NewThrottle("test", 0)
			go worker.workerStartRead(flow, statusChan, format.DefaultFormat{})

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})

		It("kafka.consumer.PollBatch() panic inside", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Panic in reader routine: %v", timeout)
			worker := &ReadWorker{
				consumer:    consumer,
				id:          workerid,
				PartitionID: 0,
				offset:      kafka.OffsetBeginning,
				pollTimeout: timeout,
				kafkaReader: &KafkaReader{
					stop:      false,
					QuitAtEOF: true,
				},
			}
			consumer.EXPECT().PollBatch(timeout).Do(
				func(c int) {
					panic(c)
				})

			consumer.EXPECT().Close()

			flow := flow.NewThrottle("test", 0)

			go worker.workerStartRead(flow, statusChan, format.DefaultFormat{})

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
		})
	})

	Describe("test GetEarliestOffsets", func() {

		It("when GetMetadata returns error", func() {
			consumer := NewMockkafkaMetadataConsumer(ctrl)
			topic := "test"
			timeout := 2000

			err := errors.New("GetMetadata return error")
			consumer.EXPECT().GetMetadata(&topic, false, timeout).Return(nil, err)
			reader := &KafkaReader{
				Topic:            topic,
				metadataConsumer: consumer,
			}
			defer testhelper.ShouldPanicWithMessage(err.Error())
			reader.GetKafkaOffsets()
		})

		It("when OffsetsForTimes returns error", func() {
			consumer := NewMockkafkaMetadataConsumer(ctrl)
			topic := "test"
			timeout := 2000
			//mock get metadata
			meta := &kafka.Metadata{
				Topics: make(map[string]kafka.TopicMetadata, 1),
			}
			partition := kafka.PartitionMetadata{ID: 1}
			topicMetaData := kafka.TopicMetadata{
				Partitions: []kafka.PartitionMetadata{
					partition,
				},
			}
			meta.Topics[topic] = topicMetaData
			consumer.EXPECT().GetMetadata(&topic, false, timeout).Return(meta, nil)
			var low, high int64
			consumer.EXPECT().QueryWatermarkOffsets(gomock.Any(), gomock.Any(), gomock.Any()).Return(low, high, kafka.Error{})
			reader := &KafkaReader{
				Topic:            topic,
				metadataConsumer: consumer,
			}
			defer testhelper.ShouldPanicWithMessage(ErrQueryWatermarkOffsets.Error())
			reader.GetKafkaOffsets()

		})
	})

	Describe("test setPartition()", func() {
		It("when kafka.consumer.Unassign() returns error", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &ReadWorker{
				consumer: consumer,
			}
			consumer.EXPECT().Unassign().Return(errors.Errorf("error"))

			defer testhelper.ShouldPanicWithMessage("Failed to unassign read worker")
			topic := "test"
			partition := kafka.TopicPartition{
				Topic:     &topic,
				Partition: 0,
				Offset:    0,
			}
			worker.setPartition(partition)
		})

		It("when kafka.consumer.Assign() returns error", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &ReadWorker{
				consumer: consumer,
			}
			consumer.EXPECT().Unassign().Return(nil)
			consumer.EXPECT().Assign(gomock.Any()).Return(errors.Errorf("error"))

			defer testhelper.ShouldPanicWithMessage("Failed to assign read worker")
			topic := "test"
			partition := kafka.TopicPartition{
				Topic:     &topic,
				Partition: 0,
				Offset:    0,
			}
			worker.setPartition(partition)
		})
	})
	Describe("kafka reader is done", func() {
		It("empty kafka reader", func() {
			reader := &KafkaReader{}
			isDone := reader.IsDone()
			Expect(isDone).To(Equal(true))

		})
		It("kafka reader is not done if there still is working worker", func() {
			reader := &KafkaReader{
				Workers: make([]ReadWorker, 2),
			}
			reader.FinishedWorkers++
			isDone := reader.IsDone()
			Expect(isDone).To(Equal(false))
		})

		It("kafka reader is done if all workers are done", func() {
			reader := &KafkaReader{
				Workers: make([]ReadWorker, 2),
			}
			reader.FinishedWorkers++
			reader.FinishedWorkers++
			isDone := reader.IsDone()
			Expect(isDone).To(Equal(true))

		})
	})
	Describe("ReadWorker close", func() {
		It("ReadWorker will fail if the consumer failed ", func() {
			consumer := NewMockkafkaConsumer(ctrl)
			worker := &ReadWorker{
				id:       1,
				consumer: consumer,
			}
			consumer.EXPECT().Close().Return(errors.Errorf(""))
			defer testhelper.ShouldPanicWithMessage("Failed to close kafka reader 1")
			worker.closeConsumer()
		})
	})

	Describe("test getPartitionsMetadata", func() {

		It("consumer get metadata failed ", func() {
			topic := "test"
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(nil, errors.New("some error"))
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata()
			Expect(err.Error()).To(ContainSubstring("getPartitionsMetadata"))
			Expect(err.Error()).To(ContainSubstring(ErrFailToGetKafkaMetaData.Error()))
			Expect(len(got)).To(Equal(0))
		})

		It("failed to get partition", func() {
			topic := "test"
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			kafkaMetadata := &kafka.Metadata{}
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(kafkaMetadata, nil)
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata()
			Expect(err.Error()).To(ContainSubstring("getPartitionsMetadata"))
			Expect(err.Error()).To(ContainSubstring(ErrKafkaTopicNotExists.Error()))
			Expect(len(got)).To(Equal(0))
		})

		It("partition is empty", func() {
			topic := "test"
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			kafkaMetadata := &kafka.Metadata{
				Topics: map[string]kafka.TopicMetadata{topic: kafka.TopicMetadata{}},
			}
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(kafkaMetadata, nil)
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata()
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring("getPartitionsMetadata"))
			Expect(err.Error()).To(ContainSubstring(ErrKafkaTopicNotExists.Error()))
			Expect(len(got)).To(Equal(0))
		})

		It("success", func() {
			topic := "test"
			nu := 3
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			kafkaMetadata := &kafka.Metadata{
				Topics: map[string]kafka.TopicMetadata{topic: kafka.TopicMetadata{Partitions: make([]kafka.PartitionMetadata, nu)}},
			}
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(kafkaMetadata, nil)
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata()
			Expect(err).To(BeNil())
			Expect(len(got)).To(Equal(nu))
		})
	})
})
