package kafkaload

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/services"

	"github.com/greenplum-db/gp-stream-server-plugin/transformer"
	"github.com/pivotal/gp-stream-server/plugin"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/trigger"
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
	StartConsume(partition int32, offsets []int64, batchsize int) error
	StopConsume(partition int32)
	PollBatch(options rdkafka.PollOptions) []rdkafka.Message
	OffsetCommit(offsets []kafka.TopicPartition) error
	GetCommittedOffsets(partitions []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error)
}

type kafkaMetadataConsumer interface {
	Close() error
	GetMetadata(*string, bool, int) (*kafka.Metadata, error) // TODO should rely on interface
	QueryWatermarkOffsets(topic string, partition int32, timeoutMs int) (low, high int64, err error)
	OffsetsForTimes(times []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error)
}

type ReadWorker struct {
	services.JobLogger

	id          int32
	partitionID int32
	// sortedOffsets stores sorted offsets of special partition if the offsets are not aligned
	sortedOffsets []int64
	consumer      kafkaConsumer
	batchSize     int
	pollTimeout   int

	nextInsertOffset int64
	eof              bool
	// aligned indicates whether the offsets are aligned
	aligned bool
	// nextInsertOffset and eof must be accessed together,
	// use a mutex to protect get and set function.
	m sync.Mutex

	kafkaReader *KafkaReader

	transformer           plugin.Transformer
	transformerProperties map[string]string

	useHeader     bool
	binaryHeaders map[string]struct{}
}

type readWorkerStatus struct {
	id       int32
	err      error
	finished bool
	aligned  bool
}

func (worker *ReadWorker) GetOffsetInfo() (int64, bool) {
	worker.m.Lock()
	defer worker.m.Unlock()
	return worker.nextInsertOffset, worker.eof
}

// GetPartitionID returns partitionID of worker
func (worker *ReadWorker) GetPartitionID() int32 {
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

func (worker *ReadWorker) run(ctx context.Context, dataflow flow.PutFlow, statusChan chan readWorkerStatus, formatter format.Container) {
	var err error
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("unknown panic in run: %v", r)
		}
		worker.consumer.StopConsume(worker.partitionID)
		statusChan <- readWorkerStatus{id: worker.id, err: err, finished: true}
		worker.Debugf("kafka reader %s worker %v stopped", worker.kafkaReader.id, worker.id)
	}()
	worker.Debugf("kafka reader %s worker %v started", worker.kafkaReader.id, worker.id)
	var (
		fpool           = format.NewFPool()
		nextOffset, eof = worker.GetOffsetInfo()
		metaBuf         = &bytes.Buffer{}
		metadata        []byte
		header          []byte
		stop            = worker.kafkaReader.stop
		quitAtEOF       = worker.kafkaReader.quitAtEOF
		pollOptions     = rdkafka.PollOptions{
			Partition:     worker.partitionID,
			Timeout:       worker.pollTimeout,
			BatchSize:     worker.batchSize,
			WithHeader:    worker.useHeader,
			BinaryHeaders: worker.binaryHeaders,
		}
	)

	for !(stop.Get() || (quitAtEOF.Get() && eof)) {
		events := worker.consumer.PollBatch(pollOptions)
		if len(events) == 0 {
			continue
		}
		count := len(events)
		rows := make([]*format.FData, count)
		messages := 0
		hasControlMessage := false
		for _, ev := range events {
			switch ev.Err {
			case rdkafka.NoError:
				if ev.Offset != nextOffset {
					worker.Debugf("Job %v message offset gap detected: topic %v, partition %v, expected %v, got %v",
						worker.kafkaReader.id, *ev.Topic, worker.partitionID, nextOffset, ev.Offset)
				}
				nextOffset = ev.Offset + 1

				value := ev.Value

				//perform transform if transformer is enabled in job config
				if worker.transformer != nil {
					transformContext := &plugin.DefaultTransformerContextImpl{}
					transformContext.SetLogger(worker)
					transformContext.SetInput(ev.Value)
					transformContext.SetProperties(worker.transformerProperties)
					worker.transformer.GetTransformFunc()(transformContext)

					transformStatus := transformContext.GetTransformStatus()
					if transformStatus == transformer.TransformStatusAccept {
						value = transformContext.GetOutput()
					} else if transformStatus == transformer.TransformStatusError {
						err = transformContext.GetError()
						return
					} else {
						// transformer.TransformStatusReject, just drop the message
						worker.Debugf("kafka transformer reject a message from topic:%s, job name:%s",
							worker.kafkaReader.Topic, worker.kafkaReader.id)
						continue
					}
				}

				if worker.kafkaReader.useMeta {
					metaBuf.Reset()
					fmt.Fprintf(metaBuf, `{"partition": %v, "offset": %v, "topic": "%s", "timestamp": %v}`,
						ev.Partition, ev.Offset, *ev.Topic, ev.Ts)
					metadata = metaBuf.Bytes()
				}
				if worker.kafkaReader.useHeader {
					if header, err = json.Marshal(ev.Headers); err != nil {
						return
					}
				}
				if rows[messages], err = formatter.FormatData(fpool, ev.Key, value, metadata, header, string(metadata)); err != nil {
					return
				}
				messages++
				eof = false
			case rdkafka.ErrPartitionEOF:
				eof = true
			case rdkafka.ErrControlMessage:
				worker.Debugf("Job %v control message partition %v, offset %v", worker.kafkaReader.id, worker.partitionID, ev.Offset)
				nextOffset = ev.Offset + 1
				hasControlMessage = true
			default:
				errStr := rdkafka.GetErrorStringFromCode(ev.Err)
				err = fmt.Errorf("kafka read worker %d got error: %s", worker.id, errStr)
				return
			}
		}
		if messages > 0 || hasControlMessage {
			data := KafkaFlowData{
				DefaultFlowData: flow.DefaultFlowData{Data: rows[:messages]},
				Offset:          nextOffset,
				PartitionID:     worker.id,
				Topic:           worker.kafkaReader.Topic,
				Aligned:         worker.kafkaReader.aligned,
			}
			dataPut := dataflow.Put(ctx, &data)
			if dataPut >= 0 {
				if !worker.aligned {
					worker.Debugf("next offset of %d: %d", worker.id, nextOffset)
					len := len(worker.sortedOffsets)
					if len >= 1 && nextOffset >= worker.sortedOffsets[len-1] {
						worker.aligned = true
						statusChan <- readWorkerStatus{id: worker.id, err: nil, finished: false, aligned: true}
					}
				}
				worker.SetOffsetInfo(nextOffset, eof)
			} else {
				worker.Debugf("worker %d fail to put %d messages", worker.id, messages)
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
	services.JobLogger

	id              string
	Topic           string
	Partitions      []int
	BatchSize       int
	PollTimeout     int
	Workers         []ReadWorker
	DataFlow        flow.PutFlow
	abort           context.CancelFunc
	StatusChan      chan readWorkerStatus
	FinishedWorkers int
	Offsets         map[int32]int64

	metadataConsumer kafkaMetadataConsumer
	format           format.Container
	quitAtEOF        *trigger.Trigger
	stop             *trigger.Trigger
	closed           *trigger.Trigger
	done             *trigger.Trigger
	useMeta          bool
	useHeader        bool
	binaryHeaders    map[string]struct{}
	aligned          bool

	earliest, latest map[int32]int64
	consumerIndex    []int
	consumers        []kafkaConsumer
	builder          *KafkaConsumerBuilder

	transformer           plugin.Transformer
	transformerProperties map[string]string
}

// IsDone returns true when all workers have finished
func (reader *KafkaReader) IsDone() bool {
	return reader.FinishedWorkers == len(reader.Workers)
}

// IsAligned returns true when all workers' offsets are aligned
func (reader *KafkaReader) IsAligned() bool {
	for i := range reader.Workers {
		if !reader.Workers[i].aligned {
			return false
		}
	}
	return true
}

func NewKafkaReader(config *kafkaconfig.ForeignSourceJobConfig, format format.Container, readerID string, useMeta, useHeader bool,
	binaryHeaders []string, builder *KafkaConsumerBuilder, transformer plugin.Transformer) *KafkaReader {
	var transformerProperties map[string]string
	if config.Input.Transformer != nil {
		transformerProperties = config.Input.Transformer.Properties
	}
	var binaryHeadersMap = make(map[string]struct{})
	for _, header := range binaryHeaders {
		binaryHeadersMap[header] = struct{}{}
	}
	return &KafkaReader{
		id:                    readerID,
		Offsets:               make(map[int32]int64),
		Partitions:            config.Source.GetPartitions(),
		Topic:                 config.Source.Topic,
		BatchSize:             config.Poll.BatchSize,
		PollTimeout:           int(config.Poll.Timeout),
		format:                format,
		useMeta:               useMeta,
		useHeader:             useHeader,
		binaryHeaders:         binaryHeadersMap,
		builder:               builder,
		transformer:           transformer,
		transformerProperties: transformerProperties,
	}
}

func (reader *KafkaReader) initSimple() (err error) {
	if nil == reader.metadataConsumer {
		metaConsumer, err := reader.builder.NewMetadataConsumer()
		if nil != err {
			return err
		}
		reader.metadataConsumer = metaConsumer
	}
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
	if useHighLevelConsumer {
		reader.consumerIndex = reader.highLevelConsumerIndex(partitionMeta)
	} else {
		reader.consumerIndex = reader.extractConsumerIndex(partitionMeta)
	}
	return
}

func (reader *KafkaReader) Init(quitAtEOF bool) (err error) {
	reader.quitAtEOF = trigger.NewTrigger(quitAtEOF)
	reader.stop = trigger.NewTrigger(false)
	reader.closed = trigger.NewTrigger(false)
	reader.done = trigger.NewTrigger(false)
	reader.FinishedWorkers = 0
	err = reader.initSimple()
	return
}

// high level consumer doesn't support shared connection now.
func (reader *KafkaReader) highLevelConsumerIndex(metadata []kafka.PartitionMetadata) []int {
	partCount := len(metadata)
	consumerIndex := make([]int, partCount)
	for i := 0; i < partCount; i++ {
		consumerIndex[i] = i
	}
	return consumerIndex
}

// extractConsumerIndex allocates shared consumers for every partition.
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
// across all brokers. Then connections is roughly equal to P.
// In extreme case where leader of every partition is the same broker,
// this strategy is essentially the same to previous strategy, where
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

func (reader *KafkaReader) extractEarliestAndLatestOffset(topic string, metadata []kafka.PartitionMetadata) (earliest, latest map[int32]int64, err error) {
	earliest = make(map[int32]int64)
	latest = make(map[int32]int64)
	for _, part := range metadata {
		low, high, err1 := reader.metadataConsumer.QueryWatermarkOffsets(topic, part.ID, queryKafkaTimeoutMilisecond)
		if err1 != nil {
			err = util.ErrWrap(err1, ErrQueryWatermarkOffsets.Error())
			return
		}
		earliest[part.ID] = low
		latest[part.ID] = high
	}
	return
}

func (reader *KafkaReader) InitConsumers() (err error) {
	if 0 != len(reader.consumers) {
		// already set by dryrun mock
		return nil
	}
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
		var consumer kafkaConsumer
		if useHighLevelConsumer {
			reader.Debugf("use high level consumer")
			var highLevelConsumer *highLevelConsumer
			highLevelConsumer, err = newHighLevelConsumer(reader.Topic, reader.builder)
			highLevelConsumer.SetLogger(reader)
			consumer = highLevelConsumer
		} else {
			reader.Debugf("use shared consumer")
			consumer, err = newSharedConsumer(reader.Topic, reader.builder)
		}
		if err != nil {
			err = util.ErrWrap(err, "Failed to create kafka reader")
			return
		}
		reader.Debugf("new Consumer: %v, %v", reader.id, consumer)
		reader.consumers[i] = consumer
	}
	return
}

func (reader *KafkaReader) InitWorkers(partitionOffsets map[int32][]int64) (err error) {
	reader.Workers = make([]ReadWorker, len(reader.Offsets))

	i := 0
	for part, offset := range reader.Offsets {
		worker := &reader.Workers[i]
		worker.SetLogger(reader)
		worker.kafkaReader = reader
		worker.id = part
		worker.partitionID = part
		worker.sortedOffsets = partitionOffsets[part]
		if len(worker.sortedOffsets) <= 1 {
			worker.aligned = true
		} else {
			worker.aligned = false
		}
		//need initialize the offsets on starting or resuming
		worker.SetOffsetInfo(offset, false)
		if worker.batchSize = reader.BatchSize; worker.batchSize <= 0 {
			return errors.New("initWorkers batchSize must > 0")
		}
		if worker.pollTimeout = reader.PollTimeout; worker.pollTimeout <= 0 {
			return errors.New("initWorkers pollTimeout must > 0")
		}

		worker.transformer = reader.transformer
		worker.transformerProperties = reader.transformerProperties

		worker.useHeader = reader.useHeader
		worker.binaryHeaders = reader.binaryHeaders

		// Choose the shared consumer according to index allocation in Init()
		worker.consumer = reader.consumers[reader.consumerIndex[i]]
		err = worker.consumer.StartConsume(part, worker.sortedOffsets, worker.batchSize)
		if err != nil {
			err = util.ErrWrap(err, "StartConsume failed")
			break
		}
		i++
	}
	if reader.IsAligned() {
		reader.Infof("All workers are aligned after initialization")
		reader.aligned = true
	}
	reader.StatusChan = make(chan readWorkerStatus)
	return
}

func (reader *KafkaReader) Close(withAbort bool) {
	if reader.closed == nil {
		return
	}

	if !reader.closed.Set() {
		return
	}

	if reader.stop.Get() {
		return
	}
	reader.stop.Set()
	if withAbort && reader.DataFlow != nil && reader.abort != nil {
		reader.abort()
	}
}

// GetKafkaOffsets is Used for getting partition and earliest offset from kafka
func (reader *KafkaReader) GetKafkaOffsets() (earliest, latest map[int32]int64, err error) {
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
	reader.Debug("metadataConsumer OffsetsForTimes")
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
	reader.Debugf("reader: %v topic: %s has %d partitions", reader.id, topic, count)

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
	reader.Debugf("reader: %v reads %d partitions of topic %s", reader.id, len(metadata), topic)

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
			reader.Errorf("Failed to close kafka reader %v", e)
		} else {
			reader.Debugf("Close kafka reader %d", i)
		}
	}
}

func (reader *KafkaReader) waitReaderDone() {
	defer func() {
		reader.DataFlow.Close()
		//no need to check the channel done
		reader.done.Set()
		reader.closed.Set()
	}()
	for {
		status := <-reader.StatusChan
		if status.aligned {
			if reader.IsAligned() {
				reader.Infof("All workers are aligned")
				reader.aligned = true
			}
		}
		if status.finished {
			reader.FinishedWorkers++
			if status.err != nil {
				reader.Errorf("Worker %s.%d failed due to %+v", reader.id, status.id, status.err)
				//close other workers if one has error
				reader.Close(false)
			}
		}
		// Wait for all workers to finish here.
		// Workers won't restart after finish. No need to reset the finish count.
		if reader.IsDone() {
			reader.Debugf("All workers of kafka reader %s are finished", reader.id)
			break
		}
	}
}

func (reader *KafkaReader) Start(ctx context.Context) {
	ctxWorker, abort := context.WithCancel(ctx)
	reader.abort = abort
	for i := range reader.Workers {
		go func(j int) {
			reader.Workers[j].run(ctxWorker, reader.DataFlow, reader.StatusChan, reader.format)
		}(i)
	}
	go reader.waitReaderDone()
}

func (reader *KafkaReader) Commit(nextOffsets map[int32]int64) (err error) {
	offsets := []kafka.TopicPartition{}

	for i := range reader.Workers {
		partition := reader.Workers[i].partitionID
		offset := kafka.TopicPartition{
			Topic:     &reader.Topic,
			Partition: partition,
		}
		endOffset := nextOffsets[partition]
		// handle the beginning offset
		if endOffset > 0 {
			offset.Offset = kafka.Offset(endOffset)
			offsets = append(offsets, offset)
		}
	}
	return reader.Workers[0].consumer.OffsetCommit(offsets)
}

func (reader *KafkaReader) GetCommittedOffsets() (map[int32]int64, error) {
	partitions := []kafka.TopicPartition{}
	for i := range reader.consumers {
		partition := kafka.TopicPartition{
			Topic:     &reader.Topic,
			Partition: int32(i),
		}
		partitions = append(partitions, partition)
	}
	offsets, err := reader.consumers[0].GetCommittedOffsets(partitions, 2000)
	if err != nil {
		return nil, err
	}
	offsetMap := make(map[int32]int64)
	for _, v := range offsets {
		// offset for the beginning
		if v.Offset == kafka.OffsetInvalid {
			reader.Infof("get invalid committed offset, will start from beginning")
			offsetMap[v.Partition] = 0
		} else {
			offsetMap[v.Partition] = int64(v.Offset)
		}
	}
	return offsetMap, nil
}

// poll once batch from all partitions
func (reader *KafkaReader) pollBatchOfAllPartitions(ctx context.Context, formatter format.Container) (data []*KafkaFlowData, err error) {
	wnum := len(reader.Workers)
	pullFunc := func() (hasData bool) {
		wg := sync.WaitGroup{}
		wg.Add(wnum)
		data = make([]*KafkaFlowData, wnum)
		for i := range reader.Workers {
			go func(j int) {
				defer wg.Done()
				kdata, err1 := reader.Workers[j].consumeOnce(formatter)
				if nil != err1 {
					err = err1
					return
				}
				data[j] = kdata
				if nil != kdata && len(kdata.GetData()) > 0 {
					hasData = true
				}
			}(i)
		}
		wg.Wait()
		return
	}

	for !pullFunc() {
		if nil != err {
			return
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		time.Sleep(time.Second * 1)
	}
	return
}

func (reader *KafkaReader) closeAllWorkers() {
	for i := range reader.Workers {
		reader.Workers[i].consumer.Close()
	}
}

func (worker *ReadWorker) consumeOnce(formatter format.Container) (kdata *KafkaFlowData, err error) {
	events := worker.pollEvents()
	return worker.handleEvents(events, formatter)
}

func (worker *ReadWorker) pollEvents() (events []rdkafka.Message) {
	pollOptions := rdkafka.PollOptions{
		Partition:     worker.partitionID,
		Timeout:       worker.pollTimeout,
		BatchSize:     worker.batchSize,
		WithHeader:    worker.useHeader,
		BinaryHeaders: worker.binaryHeaders,
	}
	events = worker.consumer.PollBatch(pollOptions)
	return
}

func (worker *ReadWorker) composeMetadata(e rdkafka.Message) []byte {
	if !worker.kafkaReader.useMeta {
		return nil
	}
	return []byte(fmt.Sprintf(
		`{"partition": %v, "offset": %v, "topic": "%s", "timestamp": %v}`,
		e.Partition, e.Offset, *e.Topic, e.Ts))
}

func (worker *ReadWorker) composeHeader(e rdkafka.Message) ([]byte, error) {
	if !worker.kafkaReader.useHeader {
		return nil, nil
	}
	return json.Marshal(e.Headers)
}

func (worker *ReadWorker) handleEvents(events []rdkafka.Message, formatter format.Container) (kdata *KafkaFlowData, err error) {
	var (
		fpool    = format.NewFPool()
		rows     = make([]*format.FData, len(events))
		messages = 0
	)
	for _, ev := range events {
		switch ev.Err {
		case rdkafka.NoError:
			var (
				metadata []byte
				header   []byte
			)
			metadata = worker.composeMetadata(ev)
			if header, err = worker.composeHeader(ev); err != nil {
				return
			}
			if rows[messages], err = formatter.FormatData(fpool, ev.Key, ev.Value, metadata, header, string(metadata)); err != nil {
				return
			}
			messages++
		case rdkafka.ErrPartitionEOF:
		case rdkafka.ErrControlMessage:
		default:
			errstr := rdkafka.GetErrorStringFromCode(ev.Err)
			err = fmt.Errorf("kafka read worker %d got error: %s", worker.id, errstr)
			return
		}
	}
	kdata = &KafkaFlowData{
		DefaultFlowData: flow.DefaultFlowData{Data: rows[:messages]},
		PartitionID:     worker.id,
	}
	return
}
