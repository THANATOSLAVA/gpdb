package kafkaload

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pkg/errors"
)

type UnexpectedEvent struct{}

func (c UnexpectedEvent) String() string {
	return ""
}

var _ = Describe("kafkareader test", func() {
	var (
		ctrl          *gomock.Controller
		mockContainer *format.MockContainer
	)
	BeforeEach(func() {
		testhelper.SetupTestLogger()
		ctrl = gomock.NewController(T)
		mockContainer = format.NewMockContainer(ctrl)
		mockContainer.EXPECT().FormatData(gomock.Any(), gomock.Any(), gomock.Any(), nil).AnyTimes()
	})
	AfterEach(func() {
		ctrl.Finish()
	})

	Describe("test run()", func() {
		It("kafka.consumer.PollBatch() returns kafka.Error", func() {
			statusChan := make(chan readWorkerStatus)
			consumer := NewMockkafkaConsumer(ctrl)
			timeout := 2000
			var workerid int32 = 5
			errorMsg := fmt.Sprintf("Kafka read worker %d got error", workerid)
			worker := &ReadWorker{
				consumer:         consumer,
				id:               workerid,
				partitionID:      workerid,
				nextInsertOffset: int64(kafka.OffsetBeginning),
				pollTimeout:      timeout,
				kafkaReader:      &KafkaReader{},
			}
			consumer.EXPECT().PollBatch(workerid, timeout).Return([]kafka.Event{kafka.Error{}})
			consumer.EXPECT().StopConsume(workerid)
			flow := flow.NewThrottle("test", 0)
			go worker.run(context.Background(), flow, statusChan, mockContainer)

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
				consumer:         consumer,
				id:               workerid,
				partitionID:      workerid,
				nextInsertOffset: int64(kafka.OffsetBeginning),
				pollTimeout:      timeout,
				kafkaReader:      &KafkaReader{},
			}
			worker.kafkaReader.quitAtEOF.Store(true)
			consumer.EXPECT().PollBatch(workerid, timeout).Times(timeoutCnt).Return(nil)
			consumer.EXPECT().PollBatch(workerid, timeout).Return([]kafka.Event{kafka.PartitionEOF{}})
			consumer.EXPECT().StopConsume(workerid)

			flow := flow.NewThrottle("test", 0)

			go worker.run(context.Background(), flow, statusChan, mockContainer)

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
				consumer:         consumer,
				id:               workerid,
				partitionID:      workerid,
				nextInsertOffset: int64(kafka.OffsetBeginning),
				pollTimeout:      timeout,
				kafkaReader:      &KafkaReader{},
			}
			worker.kafkaReader.quitAtEOF.Store(true)
			consumer.EXPECT().PollBatch(workerid, timeout).Return([]kafka.Event{kafka.PartitionEOF{}})
			consumer.EXPECT().StopConsume(workerid)

			flow := flow.NewThrottle("test", 0)
			go worker.run(context.Background(), flow, statusChan, mockContainer)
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
				consumer:         consumer,
				id:               workerid,
				partitionID:      workerid,
				nextInsertOffset: int64(kafka.OffsetBeginning),
				pollTimeout:      timeout,
				kafkaReader:      &KafkaReader{},
			}
			worker.kafkaReader.quitAtEOF.Store(true)

			msgs := make([]kafka.Event, kafkaMsgCount+1)
			for i := 0; i < kafkaMsgCount; i++ {
				msgs[i] = &kafka.Message{Value: []byte(kafkaMsg)}
			}

			msgs[kafkaMsgCount] = kafka.PartitionEOF{}
			consumer.EXPECT().PollBatch(workerid, timeout).Return(msgs)
			consumer.EXPECT().StopConsume(workerid)

			// batch size should be bigger than message count
			getflow := flow.NewThrottle("test", 1)

			go worker.run(context.Background(), getflow, statusChan, mockContainer)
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
				consumer:         consumer,
				id:               workerid,
				partitionID:      workerid,
				nextInsertOffset: int64(kafka.OffsetBeginning),
				pollTimeout:      timeout,
				kafkaReader:      &KafkaReader{},
			}
			worker.kafkaReader.quitAtEOF.Store(true)
			consumer.EXPECT().PollBatch(workerid, timeout).Return([]kafka.Event{UnexpectedEvent{}})
			consumer.EXPECT().StopConsume(workerid)

			flow := flow.NewThrottle("test", 0)
			go worker.run(context.Background(), flow, statusChan, mockContainer)

			select {
			case s := <-statusChan:
				Expect(s.id).To(Equal(workerid))
				Expect(strings.Contains(s.err.Error(), errorMsg)).To(BeTrue())
			case <-time.After(time.Second):
				Fail("Timeout")
			}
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
			got, err := reader.getPartitionsMetadata(brokerDial)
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
			got, err := reader.getPartitionsMetadata(brokerDial)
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
			got, err := reader.getPartitionsMetadata(brokerDial)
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
			got, err := reader.getPartitionsMetadata(brokerDial)
			Expect(err).To(BeNil())
			Expect(len(got)).To(Equal(nu))
		})

		It("with broker and successfully connected", func() {
			fakeBrokerDial := func(address string) error {
				return nil
			}
			topic := "test"
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			kafkaMetadata := &kafka.Metadata{
				Topics: map[string]kafka.TopicMetadata{
					topic: {
						Topic: topic,
						Partitions: []kafka.PartitionMetadata{
							{ID: 0, Leader: 1},
							{ID: 1, Leader: 2},
							{ID: 2, Leader: 3},
						},
					}},
				Brokers: []kafka.BrokerMetadata{
					{ID: 1, Host: "localhost", Port: 9092},
					{ID: 2, Host: "localhost", Port: 9093},
					{ID: 3, Host: "localhost", Port: 9094},
				},
			}
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(kafkaMetadata, nil)
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata(fakeBrokerDial)
			Expect(err).To(BeNil())
			Expect(got).To(HaveLen(len(kafkaMetadata.Topics[topic].Partitions)))
		})

		It("with broker and one broker's connection failed ", func() {
			fakeBrokerDial := func(address string) (err error) {
				if address == "localhost:9094" {
					err = errors.Errorf("connecting [%v] failed with err: %v", address, "fake error")
				}
				return
			}
			topic := "test"
			mconsumer := NewMockkafkaMetadataConsumer(ctrl)
			kafkaMetadata := &kafka.Metadata{
				Topics: map[string]kafka.TopicMetadata{
					topic: {
						Topic: topic,
						Partitions: []kafka.PartitionMetadata{
							{ID: 0, Leader: 1},
							{ID: 1, Leader: 2},
							{ID: 2, Leader: 3},
						},
					}},
				Brokers: []kafka.BrokerMetadata{
					{ID: 1, Host: "localhost", Port: 9092},
					{ID: 2, Host: "localhost", Port: 9093},
					{ID: 3, Host: "localhost", Port: 9094},
				},
			}
			mconsumer.EXPECT().GetMetadata(&topic, false, queryKafkaTimeoutMilisecond).Return(kafkaMetadata, nil)
			reader := &KafkaReader{
				id:               "1",
				metadataConsumer: mconsumer,
				Topic:            topic,
			}
			got, err := reader.getPartitionsMetadata(fakeBrokerDial)
			Expect(err.Error()).To(ContainSubstring("connecting [localhost:9094] failed with err:"))
			Expect(got).To(HaveLen(len(kafkaMetadata.Topics[topic].Partitions)))
		})
	})

	Describe("kafkareader shared consumer assignment", func() {
		It("leaders are evently distributed across brokers", func() {
			reader := &KafkaReader{}

			partitions := 1000
			brokers := 100
			meta := make([]kafka.PartitionMetadata, partitions)
			for i := 0; i < partitions; i++ {
				meta[i].ID = int32(i)
				meta[i].Leader = int32(i % brokers)
			}
			consumerIndex := reader.extractConsumerIndex(meta)
			Expect(len(consumerIndex)).To(Equal(partitions))
			for i := 0; i < partitions; i++ {
				Expect(consumerIndex[i]).To(Equal(i / brokers))
			}
		})

		It("leader of every partition is the same", func() {
			reader := &KafkaReader{}

			partitions := 10
			meta := make([]kafka.PartitionMetadata, partitions)
			for i := 0; i < partitions; i++ {
				meta[i].ID = int32(i)
				meta[i].Leader = 0
			}
			consumerIndex := reader.extractConsumerIndex(meta)
			Expect(len(consumerIndex)).To(Equal(partitions))
			// Each partition will use a new consumer
			for i := 0; i < partitions; i++ {
				Expect(consumerIndex[i]).To(Equal(i))
			}
		})

		It("leaders are not evenly distributed", func() {
			// Probably due to newly added kafka brokers to the cluster
			// after a topic is created, and a partition is added to
			// the topic.

			// We have 2 brokers, 10 partitions at the beginning
			reader := &KafkaReader{}
			old := 10
			new := 2
			partitions := old + new
			brokers := 2
			meta := make([]kafka.PartitionMetadata, partitions)
			for i := 0; i < old; i++ {
				meta[i].ID = int32(i)
				meta[i].Leader = int32(i % brokers)
			}

			// We have another broker and add 2 partition on it
			meta[old].ID = int32(old)
			meta[old].Leader = 2
			meta[old+1].ID = int32(old + 1)
			meta[old+1].Leader = 2
			consumerIndex := reader.extractConsumerIndex(meta)
			Expect(len(consumerIndex)).To(Equal(partitions))

			// First 10 partitions use 5 consumers
			for i := 0; i < old; i++ {
				Expect(consumerIndex[i]).To(Equal(i / brokers))
			}

			// Partition 10 and 11 can reuse consumer 0 and 1
			Expect(consumerIndex[old]).To(Equal(0))
			Expect(consumerIndex[old+1]).To(Equal(1))
		})
	})
})
