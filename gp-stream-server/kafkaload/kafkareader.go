package kafkaload

import (
	"time"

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
	id          int32
	partitionID int32
	offset      kafka.Offset
	consumer    kafkaConsumer
	pollTimeout int
	// statistics
	countTimeout int
	opened       bool
	quitAtEOF    bool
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
func (worker *readWorker) close() {
	if worker.opened {
		err := worker.consumer.Close()
		if err != nil {
			gplog.Fatal(err, "Failed to close kafka reader %d", worker.id)
		}
		worker.opened = false
		gplog.Info("Closed kafka reader %d", worker.id)
	} else {
		gplog.Warn("kafka reader %d is already closed", worker.id)
	}
}

func (worker *readWorker) workerStartRead(dataChan chan []byte, statusChan chan readWorkerStatus) {
	defer func() {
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

Loop:
	for {
		events := worker.consumer.Poll(worker.pollTimeout)
		if events == nil {
			gplog.Debug("Kafka read worker %d poll timeout after %d ms\n", worker.id, worker.pollTimeout)
			worker.countTimeout++
			continue
		}

		switch event := events.(type) {
		case *kafka.Message:
			gplog.Debug("Kafka read worker %d read message on %s:\n%s\n", worker.id,
				event.TopicPartition, string(event.Value))
			//Append newline at the end of the message
			dataChan <- append(event.Value, '\n')

		case kafka.OffsetsCommitted:
			gplog.Info("Kafka read worker %d offset committed: %v, continue.\n", worker.id, event)

		case kafka.PartitionEOF:
			gplog.Info("Kafka read worker %d EOF reached %v\n", worker.id, event)
			if worker.quitAtEOF {
				worker.close()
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
	DataChan       chan []byte
	StatusChan     chan readWorkerStatus
	QuitAtEOF      bool
}

func (reader *KafkaReader) Connect() {
	partitions := reader.getPartitionIDs(reader.Topic)
	reader.Workers = make([]readWorker, len(partitions))

	for i, part := range partitions {
		worker := &reader.Workers[i]
		worker.id = int32(i)
		worker.partitionID = int32(part)
		worker.offset = kafka.OffsetBeginning
		worker.countTimeout = 0
		worker.pollTimeout = 1000
		worker.quitAtEOF = reader.QuitAtEOF

		consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
			"bootstrap.servers":    reader.Broker,
			"group.id":             reader.Group,
			"session.timeout.ms":   reader.SessionTimeOut,
			"default.topic.config": kafka.ConfigMap{"auto.offset.reset": "earliest", "enable.auto.commit": "false"}})
		gplog.FatalOnError(err, "Failed to create consumer")
		worker.consumer = consumer
		gplog.Debug("Created Consumer %v\n", consumer)
		worker.opened = true

		worker.setPartition(reader.Topic, part)
	}
	reader.DataChan = make(chan []byte)
	reader.StatusChan = make(chan readWorkerStatus)
}

func (reader *KafkaReader) Close() {
	for _, worker := range reader.Workers {
		worker.close()
	}
	//TODO: cleanup goroutines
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

func (reader *KafkaReader) Start() {
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		go worker.workerStartRead(reader.DataChan, reader.StatusChan)
	}
}

func (reader *KafkaReader) Check() {
	select {
	case status := <-reader.StatusChan:
		if status.err != nil {
			gplog.Fatal(nil, "Worker %d failed due to %v", status.id, status.err)
		}
	default:
	}
}

func (reader *KafkaReader) ReadBatch(msgCount int, timeout time.Duration) [][]byte {
	result := make([][]byte, 0)
	i := 0
	timer := time.NewTimer(timeout)
messageLoop:
	for i < msgCount {
		select {
		case data := <-reader.DataChan:
			result = append(result, data)
			i++

		case <-timer.C:
			gplog.Info("read %d messages before timeout", len(result))
			break messageLoop
		}
	}

	return result
}

func (reader KafkaReader) IsClosed() bool {
	for _, reader := range reader.Workers {
		if reader.opened {
			return false
		}
	}
	return true
}
