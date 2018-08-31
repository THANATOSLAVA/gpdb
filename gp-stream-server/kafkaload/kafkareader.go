package kafkaload

import (
	"time"

	"github.com/greenplum-db/gpss/utils/flow"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	"github.com/greenplum-db/gpss/kafkaload/format"
)

var ReaderStop = false

type kafkaConsumer interface {
	Close() error
	Unassign() error
	Assign([]kafka.TopicPartition) error
	Poll(int) kafka.Event
}

type kafkaMetadataConsumer interface {
	Close() error
	GetMetadata(*string, bool, int) (*kafka.Metadata, error)
	OffsetsForTimes([]kafka.TopicPartition, int) ([]kafka.TopicPartition, error)
}

type readWorker struct {
	id                int32
	partitionID       int32
	offset            kafka.Offset
	nextInsertOffset  kafka.Offset
	firstInsertOffset kafka.Offset
	consumer          kafkaConsumer
	pollTimeout       int

	// statistics
	countTimeout int
}

type readWorkerStatus struct {
	id  int32
	err error
}

func (worker *readWorker) setPartition(partition kafka.TopicPartition) {
	err := worker.consumer.Unassign()
	gplog.FatalOnError(err, "Failed to unassign read worker")

	err = worker.consumer.Assign([]kafka.TopicPartition{partition})
	gplog.FatalOnError(err, "Failed to assign read worker")

	gplog.Info("Worker:%d set topic '%s', partition %d, offset %d\n", worker.id, *partition.Topic, partition.Partition, partition.Offset)
}

func (worker *readWorker) closeConsumer() {
	err := worker.consumer.Close()
	if err != nil {
		gplog.Fatal(err, "Failed to close kafka reader %d", worker.id)
	}
	gplog.Info("Close kafka reader %d", worker.id)
}

func (worker *readWorker) workerStartRead(dataflow flow.ThrottleFlow, statusChan chan readWorkerStatus, quitAtEOF bool, format format.Format) {
	defer func() {
		worker.closeConsumer()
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
	for !ReaderStop {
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
			message := format.FormatData(event.Key, event.Value)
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
	Broker           string
	Topic            string
	Group            int
	SessionTimeOut   int
	Workers          []readWorker
	DataFlow         flow.ThrottleFlow
	StatusChan       chan readWorkerStatus
	QuitAtEOF        bool
	FinishedWorkers  int
	Offsets          []kafka.TopicPartition
	DoneChan         chan bool
	metedataConsumer kafkaMetadataConsumer
	format           format.Format
}

// Done is true when all workers have finished
func (reader *KafkaReader) IsDone() bool {
	return reader.FinishedWorkers == len(reader.Workers)
}

func NewKafkaReader(config *Config, quitAtEOF bool, format format.Format) KafkaReader {
	reader := KafkaReader{
		Broker:         config.Kafka.Input.Source.Brokers,
		Topic:          config.Kafka.Input.Source.Topic,
		Group:          10003,
		SessionTimeOut: 2000,
		QuitAtEOF:      quitAtEOF,
		Offsets:        []kafka.TopicPartition{},
		DoneChan:       make(chan bool, 0),
	}
	consumer, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":  reader.Broker,
		"group.id":           reader.Group,
		"session.timeout.ms": reader.SessionTimeOut,
	})
	gplog.FatalOnError(err, "Failed to create kafka consumer")
	reader.metedataConsumer = consumer
	reader.format = format
	return reader
}

func (reader *KafkaReader) Connect() {
	reader.Workers = make([]readWorker, len(reader.Offsets))

	for i, part := range reader.Offsets {
		worker := &reader.Workers[i]
		worker.id = int32(i)
		worker.partitionID = int32(part.Partition)
		worker.offset = part.Offset
		//need initialize the offsets on starting or resuming
		worker.firstInsertOffset = part.Offset
		worker.nextInsertOffset = part.Offset
		worker.countTimeout = 0
		worker.pollTimeout = 1000

		consumer, err := kafka.NewLegacyConsumer(&kafka.ConfigMap{
			"bootstrap.servers":  reader.Broker,
			"session.timeout.ms": reader.SessionTimeOut,
			"enable.auto.commit": false,
		})
		gplog.FatalOnError(err, "Failed to create consumer")
		worker.consumer = consumer
		gplog.Debug("Created Consumer %v\n", consumer)

		worker.setPartition(part)
	}
	reader.StatusChan = make(chan readWorkerStatus)
}

func (reader *KafkaReader) Close() {
	// Stop is set to true, so consumer.poll will not be called() any more
	ReaderStop = true
	//unblock flow.put() in worker
	if reader.DataFlow != nil {
		reader.DataFlow.AbortPut()
	}
}

//Used for getting partiiton and earliest offset from kafka

func (reader *KafkaReader) GetEarliestOffsets() []kafka.TopicPartition {
	defer reader.metedataConsumer.Close()
	timeout := 2000
	topic := reader.Topic
	var partitionMeta []kafka.PartitionMetadata

	for {
		meta, err := reader.metedataConsumer.GetMetadata(&topic, false, timeout)
		gplog.FatalOnError(err, "Failed to get kafka meta data")
		topicMeta, ok := meta.Topics[topic]
		if !ok {
			gplog.Fatal(errors.Errorf("Failed to get partition meta data for topic:%s", topic), "")
		}
		if len(topicMeta.Partitions) == 0 {
			gplog.Info("Topic %s does not exist, Waiting....", topic)
			time.Sleep(time.Second)
			if ReaderStop {
				break
			}
		} else {
			partitionMeta = topicMeta.Partitions
			break
		}
	}
	gplog.Info("partition num=%d", len(partitionMeta))
	topicPartitions := make([]kafka.TopicPartition, 0)

	for _, part := range partitionMeta {
		topicPartitions = append(topicPartitions, kafka.TopicPartition{
			Topic:     &topic,
			Partition: part.ID,
			Offset:    kafka.OffsetBeginning,
		})
	}
	offsets, err := reader.metedataConsumer.OffsetsForTimes(topicPartitions, timeout)
	gplog.FatalOnError(err, "Failed to get earlist offsets")
	return offsets
}

func (reader *KafkaReader) SetFlow(dataFlow flow.ThrottleFlow) {
	reader.DataFlow = dataFlow
}

func (reader *KafkaReader) waitReaderDone() {
	defer func() {
		reader.DataFlow.Destroy()
		reader.DoneChan <- true
	}()
	for {
		status := <-reader.StatusChan
		reader.FinishedWorkers++
		if status.err != nil {
			gplog.Error("Worker %d failed due to %v", status.id, status.err)
			//close other workers if one has error
			reader.Close()
		}
		// Wait for all workers to finish here.
		// Workers won't restart after finish. No need to reset the finish count.
		if reader.IsDone() {
			gplog.Debug("All kafka read worker finished\n")
			break
		}
	}
}

func (reader *KafkaReader) Start() {
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		go worker.workerStartRead(reader.DataFlow, reader.StatusChan, reader.QuitAtEOF, reader.format)
	}
	go reader.waitReaderDone()
}

func (reader *KafkaReader) SetBeginningOffset() {
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		worker.firstInsertOffset = worker.nextInsertOffset
	}
}
