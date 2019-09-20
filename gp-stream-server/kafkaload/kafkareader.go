package kafkaload

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
)

const (
	queryKafkaTimeoutMilisecond = 2000
)

var (
	ErrFailToGetKafkaMetaData = errors.New("fail to get kafka meta data")
	ErrKafkaTopicNotExists    = errors.New("kafka topic not exists")
	ErrQueryWatermarkOffsets  = errors.New("fail to query water mark offsets from kafka")
)

type kafkaConsumer interface {
	Close() error
	Unassign() error
	Assign([]kafka.TopicPartition) error
	Poll(int) kafka.Event
	PollBatch(int) []kafka.Event
}

type kafkaMetadataConsumer interface {
	Close() error
	GetMetadata(*string, bool, int) (*kafka.Metadata, error) // TODO should rely on interface
	QueryWatermarkOffsets(topic string, partition int32, timeoutMs int) (low, high int64, err error)
	OffsetsForTimes(times []kafka.TopicPartition, timeoutMs int) (offsets []kafka.TopicPartition, err error)
}

const (
	Immediately = iota
	EOF
)

type ReadWorker struct {
	id                int32
	PartitionID       int32
	offset            kafka.Offset
	NextInsertOffset  kafka.Offset
	FirstInsertOffset kafka.Offset
	consumer          kafkaConsumer
	pollTimeout       int
	eof               bool

	// statistics
	countTimeout int
	kafkaReader  *KafkaReader
}

func (worker *ReadWorker) GetCurrentOffset() int64 {
	return int64(worker.NextInsertOffset)
}

func (worker *ReadWorker) EOF() bool {
	return worker.eof
}

type readWorkerStatus struct {
	id  int32
	err error
}

func (worker *ReadWorker) setPartition(partition kafka.TopicPartition) {
	err := worker.consumer.Unassign()
	gplog.FatalOnError(err, "Failed to unassign read worker")

	err = worker.consumer.Assign([]kafka.TopicPartition{partition})
	gplog.FatalOnError(err, "Failed to assign read worker")

	gplog.Info("Setup Worker:%d: topic '%s', partition %d, offset %d\n", worker.id, *partition.Topic, partition.Partition, partition.Offset)
}

func (worker *ReadWorker) closeConsumer() {
	err := worker.consumer.Close()
	if err != nil {
		gplog.Fatal(err, "Failed to close kafka reader %d", worker.id)
	}
	gplog.Debug("Close kafka reader %d", worker.id)
}

func (worker *ReadWorker) workerStartRead(dataflow flow.PutFlow, statusChan chan readWorkerStatus, format format.Format) {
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
	worker.eof = false
	for !(worker.kafkaReader.stop || (worker.kafkaReader.QuitAtEOF && worker.eof)) {
		events := worker.consumer.PollBatch(worker.pollTimeout)
		if events == nil || len(events) == 0 {
			worker.countTimeout++
			continue
		}
		count := len(events)
		rows := make([][]byte, count)
		messages := 0
		var err error
		for i := range events {
			switch event := events[i].(type) {
			case *kafka.Message:
				rows[messages], err = format.FormatData(event.Key, event.Value)
				// TODO by Xiaodong Huo(xhuo@pivotal.io)
				// remove the FatalOnError code logic when refactoring this kafkareader
				if nil != err {
					gplog.Error("formatData err is:\r\n%+v\r\n", err)
					gplog.FatalOnError(err)
				}
				messages++
				worker.offset = event.TopicPartition.Offset
				worker.eof = false
			case kafka.PartitionEOF:
				worker.eof = true
			case kafka.Error:
				gplog.Fatal(nil, "Kafka read worker %d got error: %v\n", worker.id, event)
			default:
				gplog.Fatal(nil, "Kafka read worker %d got unexpected event %v\n", worker.id, event)
			}
		}
		if messages > 0 {
			data := flow.KafkaFlowData{
				Data:        rows[:messages],
				Offset:      int64(worker.offset),
				PartitionID: worker.PartitionID,
			}
			dataPut := dataflow.Put(&data, worker.kafkaReader.ctx)
			if dataPut > 0 {
				worker.NextInsertOffset = worker.offset + 1
				gplog.Debug("worker %v put %v messages, nextOffset:%v,%s", worker.id, messages, worker.NextInsertOffset, worker.kafkaReader.id)
			} else {
				//can not send data to channel any more as it is be closed
				break
			}
		}
	}
	gplog.Info("kafka reader %s:%v stop", worker.kafkaReader.id, worker.id)
}

type KafkaReader struct {
	id             string
	Broker         string
	Topic          string
	Group          int
	SessionTimeOut int
	BatchSize      int
	PollTimeout    int
	Workers        []ReadWorker

	DataFlow  flow.PutFlow
	ctx       context.Context
	abortFunc func()

	StatusChan       chan readWorkerStatus
	QuitAtEOF        bool
	FinishedWorkers  int
	Offsets          []kafka.TopicPartition
	DoneChan         chan bool
	metadataConsumer kafkaMetadataConsumer
	format           format.Format
	stop             bool
	closeLock        sync.Mutex
	encryption       bool
	properties       map[string]string
	closed           bool
}

// Done is true when all workers have finished
func (reader *KafkaReader) IsDone() bool {
	return reader.FinishedWorkers == len(reader.Workers)
}

func NewKafkaReader(config *kafkaconfig.Config, format format.Format, readerID string) *KafkaReader {
	reader := &KafkaReader{
		DoneChan: make(chan bool, 0),
		stop:     false,
		id:       readerID,
	}
	//only kafka has pollTimeout and pollBatchSize
	pollTimeout, _ := strconv.ParseInt(config.Kafka.Poll.Timeout, 10, 64)
	kafkaPollBatchsize, _ := strconv.Atoi(config.Kafka.Poll.BatchSize)
	reader.Offsets = []kafka.TopicPartition{}
	reader.encryption = config.Kafka.Input.Source.Encryption
	reader.Broker = config.Kafka.Input.Source.Brokers
	reader.Topic = config.Kafka.Input.Source.Topic
	reader.Group = 10003
	reader.SessionTimeOut = 2000
	reader.BatchSize = kafkaPollBatchsize
	reader.PollTimeout = int(pollTimeout)
	reader.properties = config.Kafka.Properties
	reader.format = format
	reader.ctx, reader.abortFunc = context.WithCancel(context.Background())
	return reader
}

func (reader *KafkaReader) setKafkaProperties(configMap *kafka.ConfigMap) {
	for k, v := range reader.properties {
		configMap.SetKey(k, v)
		//	gplog.Debug("Reader set kafka property %s as %s", k, v)
	}
	//rdkafka default "enable.partition.eof" setting in latest version is changed from true to false
	//gpss message processing logic depend on the eof event, we need explicitly set this value in case
	//our librdkafka version need to be upgraded
	configMap.SetKey("enable.partition.eof", true)
}

func (reader *KafkaReader) Init(quitAtEOF bool) {
	reader.QuitAtEOF = quitAtEOF
	reader.stop = false
	reader.FinishedWorkers = 0
	configMap := &kafka.ConfigMap{
		"bootstrap.servers":  reader.Broker,
		"group.id":           reader.Group,
		"session.timeout.ms": reader.SessionTimeOut,
	}
	reader.setKafkaSecurity(configMap)
	reader.setKafkaProperties(configMap)
	consumer, err := kafka.NewConsumer(configMap)
	gplog.FatalOnError(err, "Failed to create kafka consumer,%s", reader.id)
	reader.metadataConsumer = consumer
}

func (reader *KafkaReader) initWorkers() {
	reader.Workers = make([]ReadWorker, len(reader.Offsets))
	for _, part := range reader.Offsets {
		partitionID := part.Partition
		worker := &reader.Workers[partitionID]
		worker.id = int32(partitionID)
		worker.PartitionID = int32(partitionID)
		worker.offset = part.Offset
		//need initialize the offsets on starting or resuming
		worker.FirstInsertOffset = part.Offset
		worker.NextInsertOffset = part.Offset
		worker.countTimeout = 0
		worker.pollTimeout = reader.PollTimeout

		configMap := &kafka.ConfigMap{
			"bootstrap.servers":  reader.Broker,
			"session.timeout.ms": reader.SessionTimeOut,
			"enable.auto.commit": false,
		}
		reader.setKafkaSecurity(configMap)
		reader.setKafkaProperties(configMap)
		consumer, err := kafka.NewLegacyBatchConsumer(configMap, reader.BatchSize)
		// TODO remove
		gplog.FatalOnError(err, "Failed to create kafka reader:%s", reader.id)
		worker.consumer = consumer

		worker.setPartition(part)
		worker.kafkaReader = reader
	}
	reader.StatusChan = make(chan readWorkerStatus)
}

func (reader *KafkaReader) setKafkaSecurity(configMap *kafka.ConfigMap) {
	if reader.encryption {
		gplog.Debug("Using ssl to connect to kafka %s,%s,%s,%s", common.GpssConfig.Certificate.CertFile,
			common.GpssConfig.Certificate.CAFile, common.GpssConfig.Certificate.KeyFile, reader.id)
		if common.GpssConfig.Certificate.CertFile == "" ||
			common.GpssConfig.Certificate.CAFile == "" ||
			common.GpssConfig.Certificate.KeyFile == "" {
			gplog.Fatal(errors.New("Missing Encryption in gpss config file"), "")
		}

		configMap.SetKey("security.protocol", "ssl")
		configMap.SetKey("ssl.ca.location", common.GpssConfig.Certificate.CAFile)
		configMap.SetKey("ssl.certificate.location", common.GpssConfig.Certificate.CertFile)
		configMap.SetKey("ssl.key.location", common.GpssConfig.Certificate.KeyFile)
	}
}

func (reader *KafkaReader) Close(mode int) {
	if reader.closed {
		return
	}

	reader.closeLock.Lock()
	defer reader.closeLock.Unlock()
	if reader.stop == true {
		return
	}
	if mode == EOF {
		reader.QuitAtEOF = true
	} else {
		reader.stop = true
	}
	// Stop is set to true, so consumer.poll will not be called() any more
	//unblock flow.put() in worker
	if reader.DataFlow != nil {
		reader.abortFunc()
	}
}

// GetKafkaOffsets is Used for getting partiiton and earliest offset from kafka
func (reader *KafkaReader) GetKafkaOffsets() ([]kafka.TopicPartition, []kafka.TopicPartition) {
	topic := reader.Topic
	var partitionMeta []kafka.PartitionMetadata
	partitionMeta, err := reader.getPartitionsMetadata()
	if nil != err {
		gplog.Fatal(err, "")
		// TODO don't panic, replace it with error return, modify the callers stack
	}
	earliest := []kafka.TopicPartition{}
	latest := []kafka.TopicPartition{}
	for _, part := range partitionMeta {
		low, high, err := reader.metadataConsumer.QueryWatermarkOffsets(topic, part.ID, queryKafkaTimeoutMilisecond)
		gplog.FatalOnError(err, ErrQueryWatermarkOffsets.Error())
		earliest = append(earliest, kafka.TopicPartition{
			Topic:     &topic,
			Partition: part.ID,
			Offset:    kafka.Offset(low),
		})

		latest = append(latest, kafka.TopicPartition{
			Topic:     &topic,
			Partition: part.ID,
			Offset:    kafka.Offset(high),
		})
	}
	return earliest, latest
}

// OffsetsForTimes return offsets by timestamp, unit should be millisecond
func (reader *KafkaReader) OffsetsForTimes(tmsp int64) (offsets []kafka.TopicPartition, err error) {
	defer func() { err = util.ErrWrap(err, "OffsetsForTimes") }()
	partitionMeta, err := reader.getPartitionsMetadata()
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
	gplog.Debug("metadataConsumer OffsetsForTimes")
	offsets, err = reader.metadataConsumer.OffsetsForTimes(offsets, queryKafkaTimeoutMilisecond)
	return
}

func (reader *KafkaReader) getPartitionsMetadata() (metadata []kafka.PartitionMetadata, err error) {
	defer func() { err = util.ErrWrap(err, "getPartitionsMetadata") }()
	topic := reader.Topic
	meta, err := reader.metadataConsumer.GetMetadata(&topic, false, queryKafkaTimeoutMilisecond)
	if nil != err {
		err = util.ErrWrapf(err, "reader: %v"+ErrFailToGetKafkaMetaData.Error(), reader.id)
		return
	}
	topicMeta, ok := meta.Topics[topic]
	if !ok {
		err = errors.Errorf("reader: %v topic:%s"+ErrKafkaTopicNotExists.Error(), reader.id, topic)
		return
	}
	count := len(topicMeta.Partitions)
	if 0 == count {
		err = errors.Errorf("reader: %v topic:%s"+ErrKafkaTopicNotExists.Error(), reader.id, topic)
	}
	metadata = topicMeta.Partitions
	gplog.Debug("reader: %v topic: %s has %d partitions", reader.id, topic, count)
	return
}

func (reader *KafkaReader) SetFlow(dataFlow flow.PutFlow) {
	reader.DataFlow = dataFlow
}

func (reader *KafkaReader) waitReaderDone() {
	defer func() {
		reader.DataFlow.Close()
		//no need to check the channel done
		reader.DoneChan <- true
		reader.closed = true
	}()
	for {
		status := <-reader.StatusChan
		reader.FinishedWorkers++
		if status.err != nil {
			gplog.Error("Worker %d failed due to %v, %s", status.id, status.err, reader.id)
			//close other workers if one has error
			reader.Close(Immediately)
		}
		// Wait for all workers to finish here.
		// Workers won't restart after finish. No need to reset the finish count.
		if reader.IsDone() {
			gplog.Debug("All kafka read worker finished,%s", reader.id)
			break
		}
	}
}

func (reader *KafkaReader) Start() {
	reader.stop = false
	for i := range reader.Workers {
		worker := &reader.Workers[i]
		go worker.workerStartRead(reader.DataFlow, reader.StatusChan, reader.format)
	}
	go reader.waitReaderDone()
}

func ParseErrorMessage(errStr string) string {
	errLevelStr := "[CRITICAL]:-"
	headerIndex := strings.Index(errStr, errLevelStr)
	if headerIndex == -1 {
		return errStr
	}
	return errStr[headerIndex+len(errLevelStr):]
}
