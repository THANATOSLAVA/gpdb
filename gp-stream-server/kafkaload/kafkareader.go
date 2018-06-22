package kafkaload

import (
	"github.com/greenplum-db/gpss/utils/flow"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"

	"github.com/confluentinc/confluent-kafka-go/kafka"
)

type kafkaConsumer interface {
	Close() error
	Unassign() error
	Assign([]kafka.TopicPartition) error
	Poll(int) kafka.Event
}

type readWorker struct {
	id                int32
	partitionID       int32
	offset            kafka.Offset
	nextInsertOffset  kafka.Offset
	firstInsertOffset kafka.Offset
	consumer          kafkaConsumer
	pollTimeout       int
	done              bool

	// statistics
	countTimeout int
}

type readWorkerStatus struct {
	id  int32
	err error
}

func (worker *readWorker) setPartition(topic string, partitionNum int32) {
	partition := kafka.TopicPartition{
		Topic:     &topic,
		Partition: partitionNum,
	}

	err := worker.consumer.Unassign()
	gplog.FatalOnError(err, "Failed to unassign read worker")

	err = worker.consumer.Assign([]kafka.TopicPartition{partition})
	gplog.FatalOnError(err, "Failed to assign read worker")

	gplog.Info("Worker:%d set topic '%s', partition %d\n", worker.id, topic, partitionNum)
}

func (worker *readWorker) closeConsumer() {
	err := worker.consumer.Close()
	if err != nil {
		gplog.Fatal(err, "Failed to close kafka reader %d", worker.id)
	}
	gplog.Info("Closed kafka reader %d", worker.id)
}

func (worker *readWorker) workerStartRead(dataflow flow.ThrottleFlow, statusChan chan readWorkerStatus, quitAtEOF bool) {
	defer func() {
		worker.done = true
		if err := recover(); err != nil {
			errMsg, ok := err.(string)
			if ok {
				statusChan <- readWorkerStatus{id: worker.id, err: errors.Errorf("%v", ParseErrorMessage(errMsg))}
			} else {
				statusChan <- readWorkerStatus{id: worker.id, err: errors.Errorf("Panic in reader routine: %v", err)}
			}
		} else {
			statusChan <- readWorkerStatus{id: worker.id, err: nil}
		}
	}()

	granularity := dataflow.GetGranularity()

	rows := make([][]byte, 0)
Loop:
	for !ReceiveSigInt {
		events := worker.consumer.Poll(worker.pollTimeout)
		if events == nil {
			gplog.Debug("Kafka read worker %d poll timeout after %d ms\n", worker.id, worker.pollTimeout)
			worker.countTimeout++
			if len(rows) > 0 {
				dataflow.Put(rows)
				worker.nextInsertOffset = worker.offset + 1
				rows = make([][]byte, 0)
			}
			continue
		}

		switch event := events.(type) {
		case *kafka.Message:
			//Append newline at the end of the message
			message := append(event.Value, '\n')
			rows = append(rows, message)
			worker.offset = event.TopicPartition.Offset
			if len(rows) >= granularity {
				dataflow.Put(rows)
				worker.nextInsertOffset = worker.offset + 1
				rows = make([][]byte, 0)
			}

		case kafka.PartitionEOF:
			gplog.Info("Kafka read worker %d EOF reached, offset %d, %d rows left\n", worker.id, worker.offset, len(rows))
			if len(rows) > 0 {
				dataflow.Put(rows)
				worker.nextInsertOffset = worker.offset + 1
				rows = make([][]byte, 0)
			}
			if quitAtEOF {
				break Loop
			}

		case kafka.Error:
			gplog.Fatal(nil, "Kafka read worker %d got error: %v\n", worker.id, event)

		default:
			gplog.Fatal(nil, "Kafka read worker %d got unexpected event %v\n", worker.id, event)
		}
	}
}

type KafkaReader struct {
	Broker         string
	Topic          string
	Group          int
	SessionTimeOut int
	Workers        []readWorker
	DataFlow       flow.ThrottleFlow
	StatusChan     chan readWorkerStatus
	QuitAtEOF      bool
	Done           bool
}

func (reader *KafkaReader) Connect() {
	partitions := reader.getPartitionIDs(reader.Topic)
	reader.Workers = make([]readWorker, len(partitions))

	for i, part := range partitions {
		worker := &reader.Workers[i]
		worker.id = int32(i)
		worker.partitionID = int32(part)
		worker.offset = kafka.OffsetBeginning
		//need initialize the offsets on starting or resuming
		worker.firstInsertOffset = 0
		worker.nextInsertOffset = 0
		worker.countTimeout = 0
		worker.pollTimeout = 1000
		worker.done = false

		consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
			"bootstrap.servers":    reader.Broker,
			"group.id":             reader.Group,
			"session.timeout.ms":   reader.SessionTimeOut,
			"enable.auto.commit":   false,
			"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest"}})
		gplog.FatalOnError(err, "Failed to create consumer")
		worker.consumer = consumer
		gplog.Debug("Created Consumer %v\n", consumer)

		worker.setPartition(reader.Topic, part)
	}
	reader.StatusChan = make(chan readWorkerStatus)
	reader.Done = false
}

func (reader *KafkaReader) Close() {
	for _, worker := range reader.Workers {
		worker.closeConsumer()
	}
}

func (reader *KafkaReader) getPartitionIDs(topic string) []int32 {
	timeout := 2000
	consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":    reader.Broker,
		"group.id":             reader.Group,
		"session.timeout.ms":   reader.SessionTimeOut,
		"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest", "enable.auto.commit": "false"}})
	gplog.FatalOnError(err, "Failed to create consumer")
	meta, err := consumer.GetMetadata(&topic, false, timeout)
	gplog.FatalOnError(err, "Failed to get kafka meta data")
	topicMeta, ok := meta.Topics[topic]
	if !ok {
		gplog.Fatal(errors.Errorf("Failed to get partition meta data for topic:%s", topic), "")
	}
	partitions := topicMeta.Partitions
	result := make([]int32, 0)
	for _, part := range partitions {
		result = append(result, part.ID)
	}

	return result
}

func (reader *KafkaReader) SetFlow(dataFlow flow.ThrottleFlow) {
	reader.DataFlow = dataFlow
}

func (reader *KafkaReader) Start() {
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		go worker.workerStartRead(reader.DataFlow, reader.StatusChan, reader.QuitAtEOF)
	}
}

func (reader *KafkaReader) SetBeginningOffset() {
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		worker.firstInsertOffset = worker.nextInsertOffset
	}
}

func (reader KafkaReader) IsDone() bool {
	for _, worker := range reader.Workers {
		if !worker.done {
			return false
		}
	}
	return true
}
