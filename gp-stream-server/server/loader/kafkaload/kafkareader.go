package kafkaload

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pivotal/gp-stream-server/utils/atom"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/pkg/errors"
)

const (
	queryKafkaTimeoutMilisecond = 2000
)

var (
	ErrFailToGetKafkaMetaData   = errors.New("fail to get kafka meta data")
	ErrKafkaTopicNotExists      = errors.New("kafka topic not exists")
	ErrQueryWatermarkOffsets    = errors.New("fail to query water mark offsets from kafka")
	ErrFailToAssignReadWorker   = errors.New("failed to assign read worker")
	ErrFailToUnassignReadWorker = errors.New("failed to unassign read worker")
	brokerDial                  func(address string) (err error)
)

func init() {
	brokerDial = func(address string) (err error) {
		conn, err := net.DialTimeout("tcp", address, 10*time.Second)
		if err != nil {
			err = util.ErrWrapf(err, "connecting [%v] failed", address)
		} else if conn != nil {
			conn.Close()
		}
		return
	}
}

type kafkaConsumer interface {
	Close() error
	StartConsume(partition int32, offset int64) error
	StopConsume(partition int32)
	PollBatch(partition int32, timeout int) []rdkafka.Message
}

type kafkaMetadataConsumer interface {
	Close() error
	GetMetadata(*string, bool, int) (*kafka.Metadata, error) // TODO should rely on interface
	QueryWatermarkOffsets(topic string, partition int32, timeoutMs int) (low, high int64, err error)
	OffsetsForTimes(times []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error)
}

type ReadWorker struct {
	id          int32
	partitionID int32
	consumer    kafkaConsumer
	pollTimeout int

	nextInsertOffset int64
	eof              bool
	// nextInsertOffset and eof must be accessed together,
	// use a mutex to protect get and set function.
	m sync.Mutex

	// statistics
	countTimeout int
	kafkaReader  *KafkaReader
}

type readWorkerStatus struct {
	id  int32
	err error
}

func (worker *ReadWorker) GetOffsetInfo() (int64, bool) {
	worker.m.Lock()
	defer worker.m.Unlock()
	return worker.nextInsertOffset, worker.eof
}

// GetPartitonID returns partitionID of worker
func (worker *ReadWorker) GetPartitonID() int32 {
	return worker.partitionID
}

func (worker *ReadWorker) SetEOF(eof bool) {
	worker.m.Lock()
	defer worker.m.Unlock()
	worker.eof = eof
}

func (worker *ReadWorker) SetOffsetInfo(offset int64, eof bool) {
	worker.m.Lock()
	defer worker.m.Unlock()
	worker.nextInsertOffset, worker.eof = offset, eof
}

func (worker *ReadWorker) run(ctx context.Context, dataflow flow.PutFlow, statusChan chan readWorkerStatus, formater format.Container) {
	var err error
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("unknown panic in run: %v", r)
		}
		worker.consumer.StopConsume(worker.partitionID)
		statusChan <- readWorkerStatus{id: worker.id, err: err}
		gpss.Glogger.Debugf("kafka reader %s worker %v stopped", worker.kafkaReader.id, worker.id)
	}()
	gpss.Glogger.Debugf("kafka reader %s worker %v started", worker.kafkaReader.id, worker.id)
	fpool := format.NewFPool()
	nextOffset, eof := worker.GetOffsetInfo()
	metabuf := &bytes.Buffer{}
	var metadata []byte
	for !(worker.kafkaReader.stop.Load() || (worker.kafkaReader.quitAtEOF.Load() && eof)) {
		events := worker.consumer.PollBatch(worker.partitionID, worker.pollTimeout)
		if len(events) == 0 {
			worker.countTimeout++
			continue
		}
		count := len(events)
		rows := make([]*format.FData, count)
		messages := 0
		for _, ev := range events {
			switch ev.Err {
			case rdkafka.NoError:
				if worker.kafkaReader.useMeta {
					metabuf.Reset()
					fmt.Fprintf(metabuf, `{"partition": %v, "offset": %v, "topic": "%s"}`,
						ev.Partition, ev.Offset, *ev.Topic)
					metadata = metabuf.Bytes()
				}
				rows[messages], err = formater.FormatData(fpool, ev.Key, ev.Value, metadata)
				if nil != err {
					return
				}
				if ev.Offset != nextOffset {
					gpss.Glogger.Debugf("Job %v message offset gap detected: topic %v, partition %v, expected %v, got %v",
						worker.kafkaReader.id, *ev.Topic, worker.partitionID, nextOffset, ev.Offset)
				}
				messages++
				nextOffset = ev.Offset + 1
				eof = false
			case rdkafka.ErrPartitionEOF:
				eof = true
			default:
				errstr := rdkafka.GetErrorStringFromCode(ev.Err)
				err = fmt.Errorf("kafka read worker %d got error: %s", worker.id, errstr)
				return
			}
		}
		if messages > 0 {
			data := flow.KafkaFlowData{
				Data:        rows[:messages],
				Offset:      nextOffset,
				PartitionID: worker.id,
			}
			dataPut := dataflow.Put(&data, ctx)
			if dataPut > 0 {
				worker.SetOffsetInfo(nextOffset, eof)
			} else {
				//can not send data to channel any more as it is be closed
				break
			}
		} else if eof {
			worker.SetEOF(eof)
		}
	}
}

// KafkaReader is a reader for kafka
type KafkaReader struct {
	id               string
	Broker           string
	Topic            string
	Partitions       []int
	Group            int
	SessionTimeOut   int
	BatchSize        int
	PollTimeout      int
	Workers          []ReadWorker
	DataFlow         flow.PutFlow
	abort            context.CancelFunc
	StatusChan       chan readWorkerStatus
	FinishedWorkers  int
	Offsets          []kafka.TopicPartition
	DoneChan         chan bool
	metadataConsumer kafkaMetadataConsumer
	format           format.Container
	quitAtEOF        atom.Bool
	stop             atom.Bool
	closeLock        sync.Mutex
	properties       map[string]string
	closed           atom.Bool
	useMeta          bool

	earliest, latest []kafka.TopicPartition
	consumerIndex    []int
	consumers        []kafkaConsumer
}

// IsDone returns true when all workers have finished
func (reader *KafkaReader) IsDone() bool {
	return reader.FinishedWorkers == len(reader.Workers)
}

func NewKafkaReader(config *kafkaconfig.Config, format format.Container, readerID string, useMeta bool) *KafkaReader {
	return &KafkaReader{
		DoneChan:       make(chan bool),
		id:             readerID,
		Offsets:        []kafka.TopicPartition{},
		Broker:         config.Source.Brokers,
		Partitions:     config.Source.GetPartitions(),
		Topic:          config.Source.Topic,
		Group:          10003,
		SessionTimeOut: 2000,
		BatchSize:      config.Poll.BatchSize,
		PollTimeout:    int(config.Poll.Timeout),
		properties:     config.Properties,
		format:         format,
		useMeta:        useMeta,
	}
}

func (reader *KafkaReader) setKafkaProperties(configMap *kafka.ConfigMap) {
	for k, v := range reader.properties {
		if k == "sasl.kerberos.kinit.cmd" && v == "" {
			v = "true"
		}
		if err := configMap.SetKey(k, v); err != nil {
			gpss.Glogger.Errorf("failed to set kafka properties. %v+", err)
		}

	}
	//rdkafka default "enable.partition.eof" setting in latest version is changed from true to false
	//gpss message processing logic depend on the eof event, we need explicitly set this value in case
	//our librdkafka version need to be upgraded
	if err := configMap.SetKey("enable.partition.eof", true); err != nil {
		gpss.Glogger.Errorf("failed to set kafka properties. %v+", err)
	}
}

func (reader *KafkaReader) Init(quitAtEOF bool) (err error) {
	reader.quitAtEOF.Store(quitAtEOF)
	reader.stop.Store(false)
	reader.FinishedWorkers = 0
	configMap := &kafka.ConfigMap{
		"bootstrap.servers":  reader.Broker,
		"group.id":           reader.Group,
		"session.timeout.ms": reader.SessionTimeOut,
	}
	reader.setKafkaProperties(configMap)
	consumer, err := kafka.NewConsumer(configMap)
	if err != nil {
		err = util.ErrWrapf(err, "failed to create kafka consumer: %s", reader.id)
		return
	}
	reader.metadataConsumer = consumer

	topic := reader.Topic
	partitionMeta, err := reader.getPartitionsMetadata(brokerDial)
	if nil != err {
		return
	}

	earliest, latest, err := reader.extractEarliestAndLatestOffset(topic, partitionMeta)
	if nil != err {
		return
	}
	reader.earliest = earliest
	reader.latest = latest

	// Decide which consumer to use for each partition.
	reader.consumerIndex = reader.extractConsumerIndex(partitionMeta)
	return
}

// extractConsumerIndex allocates shared consumers for every patition.
// Each shared consumer have one connection with every broker. Best
// performance is achieved if it's shared on partitions with different
// leaders.
//
// For example, 6 partitions in 2 brokers. We will create 3 shared
// consumers, each serves 2 partitions.
//
// We first count how many partitions each broker is leader for. This
// is the minimum number of shared consumers we need. Ideally it should
// be roughly equal to P/B where P is the number of partitions and B is
// the number of broker nodes. This will give us P TCP connections and
// threads.
//
// The current assumption is that partitions are distributed uniformly
// across all brokers. Then connections is roughly eauql to P.
// In extreme case where leader of every partition is the same broker,
// this stragegy is essentially the same to previous stragegy, where
// we create a consumer for each partition and P*B connections are
// required.
func (reader *KafkaReader) extractConsumerIndex(metadata []kafka.PartitionMetadata) []int {
	consumerIndex := make([]int, len(metadata))
	brokerAllocation := make(map[int]int)

	for i, part := range metadata {

		leader := int(part.Leader)
		count, ok := brokerAllocation[leader]
		if ok {
			brokerAllocation[leader] = count + 1
			consumerIndex[i] = count
		} else {
			brokerAllocation[leader] = 1
			consumerIndex[i] = 0
		}
	}
	return consumerIndex
}

func (reader *KafkaReader) extractEarliestAndLatestOffset(topic string, metadata []kafka.PartitionMetadata) (earliest, latest []kafka.TopicPartition, err error) {
	earliest = make([]kafka.TopicPartition, len(metadata))
	latest = make([]kafka.TopicPartition, len(metadata))
	for i, part := range metadata {
		low, high, err1 := reader.metadataConsumer.QueryWatermarkOffsets(topic, part.ID, queryKafkaTimeoutMilisecond)
		if err1 != nil {
			err = util.ErrWrap(err1, ErrQueryWatermarkOffsets.Error())
			return
		}

		earliest[i] = kafka.TopicPartition{
			Topic:     &topic,
			Partition: part.ID,
			Offset:    kafka.Offset(low),
		}

		latest[i] = kafka.TopicPartition{
			Topic:     &topic,
			Partition: part.ID,
			Offset:    kafka.Offset(high),
		}
	}
	return
}

func (reader *KafkaReader) InitWorkers() (err error) {
	reader.Workers = make([]ReadWorker, len(reader.Offsets))
	consumerNeeded := 0
	// Find out the max number of partition a broker is leader for.
	// We will create same number of consumers.
	for _, c := range reader.consumerIndex {
		if c >= consumerNeeded {
			consumerNeeded = c + 1
		}
	}
	reader.consumers = make([]kafkaConsumer, consumerNeeded)
	for i := 0; i < consumerNeeded; i++ {
		var consumer *sharedConsumer
		consumer, err = newSharedConsumer(reader.Topic, reader.Broker, reader.properties)
		if err != nil {
			err = util.ErrWrap(err, "Failed to create kafka reader")
			return
		}
		gpss.Glogger.Debugf("newSharedConsumer: %v, %v", reader.id, consumer.consumer)
		reader.consumers[i] = consumer
	}

	for i, part := range reader.Offsets {
		partitionID := part.Partition
		worker := &reader.Workers[i]
		worker.kafkaReader = reader
		worker.id = partitionID
		worker.partitionID = partitionID
		//need initialize the offsets on starting or resuming
		worker.SetOffsetInfo(int64(part.Offset), false)
		worker.countTimeout = 0
		worker.pollTimeout = reader.PollTimeout
		if worker.pollTimeout <= 0 {
			return errors.New("initWorkers pollTimeout must > 0")
		}

		// Choose the shared consumer according to index allocation in Init()
		worker.consumer = reader.consumers[reader.consumerIndex[i]]
		err = worker.consumer.StartConsume(partitionID, int64(part.Offset))
		if err != nil {
			err = util.ErrWrap(err, "StartConsume failed")
		}
	}
	reader.StatusChan = make(chan readWorkerStatus)
	return
}

func (reader *KafkaReader) Close(mode int) {
	if reader.closed.Load() {
		return
	}

	reader.closeLock.Lock()
	defer reader.closeLock.Unlock()
	if reader.stop.Load() {
		return
	}
	if mode == job.JobStopEOF {
		reader.quitAtEOF.Store(true)
	} else {
		reader.stop.Store(true)
	}

	if reader.DataFlow != nil && reader.abort != nil {
		reader.abort()
	}
}

// GetKafkaOffsets is Used for getting partiiton and earliest offset from kafka
func (reader *KafkaReader) GetKafkaOffsets() (earliest []kafka.TopicPartition, latest []kafka.TopicPartition, err error) {
	earliest = reader.earliest
	latest = reader.latest
	return
}

// OffsetsForTimes return offsets by timestamp, unit should be millisecond
func (reader *KafkaReader) OffsetsForTimes(tmsp int64) (offsets []kafka.TopicPartition, err error) {
	defer func() { err = util.ErrWrap(err, "OffsetsForTimes") }()
	partitionMeta, err := reader.getPartitionsMetadata(brokerDial)
	if nil != err {
		return
	}
	count := len(partitionMeta)
	offsets = make([]kafka.TopicPartition, count)
	topic := reader.Topic
	for i := 0; i < count; i++ {
		pm := partitionMeta[i]
		paid, errCode := pm.ID, pm.Error.Code()
		if errCode != kafka.ErrNoError {
			err = errors.New(pm.Error.String())
			return
		}
		offsets[i] = kafka.TopicPartition{
			Topic:     &topic,
			Partition: paid,
			Offset:    kafka.Offset(tmsp),
		}
	}
	gpss.Glogger.Debug("metadataConsumer OffsetsForTimes")
	offsets, err = reader.metadataConsumer.OffsetsForTimes(offsets, queryKafkaTimeoutMilisecond)
	return
}

func (reader *KafkaReader) getPartitionsMetadata(dial func(address string) error) (metadata []kafka.PartitionMetadata, err error) {
	defer func() { err = util.ErrWrap(err, "getPartitionsMetadata") }()
	topic := reader.Topic
	meta, err := reader.metadataConsumer.GetMetadata(&topic, false, queryKafkaTimeoutMilisecond)
	if nil != err {
		err = util.ErrWrapf(err, "reader: %v "+ErrFailToGetKafkaMetaData.Error(), reader.id)
		return
	}
	topicMeta, ok := meta.Topics[topic]
	if !ok {
		err = errors.Errorf("reader: %v topic:%s "+ErrKafkaTopicNotExists.Error(), reader.id, topic)
		return
	}
	count := len(topicMeta.Partitions)
	if 0 == count {
		err = errors.Errorf("reader: %v topic:%s "+ErrKafkaTopicNotExists.Error(), reader.id, topic)
	}
	gpss.Glogger.Debugf("reader: %v topic: %s has %d partitions", reader.id, topic, count)

	if len(reader.Partitions) == 0 {
		metadata = topicMeta.Partitions
	} else {
		metadata = make([]kafka.PartitionMetadata, len(reader.Partitions))
		for i, partID := range reader.Partitions {
			found := false
			for _, partition := range topicMeta.Partitions {
				if partition.ID == int32(partID) {
					metadata[i] = partition
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("partition %d not found in metadata", partID)
			}
		}
	}
	gpss.Glogger.Debugf("reader: %v reads %d partitions of topic %s", reader.id, len(metadata), topic)

	// There is a rdkafka issue https://github.com/edenhill/librdkafka/issues/2588 which will lead to
	// the hang of rd_kafka_query_watermark_offsets API when encountering network problem.
	// The following "check brokers' connections" could find the network problem in advance and bypass
	// the hang call.
	brokers := meta.Brokers
	if brokers == nil {
		return
	}
	for _, pMetadata := range metadata {
		for _, broker := range brokers {
			if broker.ID == pMetadata.Leader && broker.Host != "" && broker.Port != 0 {
				if err = dial(fmt.Sprintf("%s:%d", broker.Host, broker.Port)); err != nil {
					return
				}
			}
		}
	}
	return
}

func (reader *KafkaReader) SetFlow(dataFlow flow.PutFlow) {
	reader.DataFlow = dataFlow
}

func (reader *KafkaReader) closeConsumers() {
	for i, c := range reader.consumers {
		e := c.Close()
		if e != nil {
			gpss.Glogger.Errorf("Failed to close kafka reader %v", e)
		} else {
			gpss.Glogger.Debugf("Close kafka reader %d", i)
		}
	}
}

func (reader *KafkaReader) waitReaderDone() {
	defer func() {
		reader.DataFlow.Close()
		reader.closeConsumers()
		//no need to check the channel done
		reader.DoneChan <- true
		reader.closed.Store(true)
	}()
	for {
		status := <-reader.StatusChan
		reader.FinishedWorkers++
		if status.err != nil {
			gpss.Glogger.Errorf("Worker %s.%d failed due to %+v", reader.id, status.id, status.err)
			//close other workers if one has error
			reader.Close(job.JobStopImmediately)
		}
		// Wait for all workers to finish here.
		// Workers won't restart after finish. No need to reset the finish count.
		if reader.IsDone() {
			gpss.Glogger.Debugf("All workers of kafka reader %s are finished", reader.id)
			break
		}
	}
}

func (reader *KafkaReader) Start() {
	reader.stop.Store(false)
	ctx, abort := context.WithCancel(context.Background())
	reader.abort = abort
	for i := range reader.Workers {
		go func(j int) {
			reader.Workers[j].run(ctx, reader.DataFlow, reader.StatusChan, reader.format)
			gpss.Glogger.Debugf("kafka reader %s worker %v stopped", reader.id, reader.Workers[j].id)
		}(i)
	}
	go reader.waitReaderDone()
}
