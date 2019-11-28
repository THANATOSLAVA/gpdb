package kafkaload

import (
	"context"
	"fmt"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/atom"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
)

const (
	queryKafkaTimeoutMilisecond = 2000
)

var (
	ErrFailToGetKafkaMetaData   = errors.New("fail to get kafka meta data")
	ErrKafkaTopicNotExists      = errors.New("kafka topic not exists")
	ErrQueryWatermarkOffsets    = errors.New("fail to query water mark offsets from kafka")
	ErrFailToAssignReadWorker   = errors.New("Failed to assign read worker")
	ErrFailToUnassignReadWorker = errors.New("Failed to unassign read worker")
	brokerDial                  func(address string) (err error)
	errGpssConfigIsNil          = errors.New("gpss config is nil")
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
	Immediately = int(api.StopMode_STOP_IMMEDIATELY)
	EOF         = int(api.StopMode_STOP_EOF)
)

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

func (worker *ReadWorker) setPartition(partition kafka.TopicPartition) (err error) {
	err = worker.consumer.Unassign()
	if err != nil {
		err = util.ErrWrap(err, ErrFailToUnassignReadWorker.Error())
		return
	}

	err = worker.consumer.Assign([]kafka.TopicPartition{partition})
	if err != nil {
		err = util.ErrWrap(err, ErrFailToAssignReadWorker.Error())
		return
	}
	gplog.Info("Setup Worker:%d: topic '%s', partition %d, offset %d\n", worker.id, *partition.Topic, partition.Partition, partition.Offset)
	return
}

func (worker *ReadWorker) closeConsumer() {
	e := worker.consumer.Close()
	if e != nil {
		gplog.Error("Failed to close kafka reader %d", worker.id)
	} else {
		gplog.Debug("Close kafka reader %d", worker.id)
	}
}

func (worker *ReadWorker) workerStartRead(dataflow flow.PutFlow, statusChan chan readWorkerStatus, formater format.Format) {
	var err error
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("Unknown panic in workerStartRead: %v", r)
		}
		worker.closeConsumer()
		statusChan <- readWorkerStatus{id: worker.id, err: err}
	}()
	fpool := format.NewFPool()
	offset, eof := worker.GetOffsetInfo()
	for !(worker.kafkaReader.stop.Load() || (worker.kafkaReader.quitAtEOF.Load() && eof)) {
		events := worker.consumer.PollBatch(worker.pollTimeout)
		if events == nil || len(events) == 0 {
			worker.countTimeout++
			continue
		}
		count := len(events)
		rows := make([]*format.FData, count)
		messages := 0
		for i := range events {
			switch event := events[i].(type) {
			case *kafka.Message:
				rows[messages], err = formater.FormatData(fpool, event.Key, event.Value)
				if nil != err {
					return
				}
				messages++
				offset = int64(event.TopicPartition.Offset)
				eof = false
			case kafka.PartitionEOF:
				eof = true
			case kafka.Error:
				err = util.ErrWrapf(event, "Kafka read worker %d got error", worker.id)
				return
			default:
				err = fmt.Errorf("Kafka read worker %d got unexpected event %v", worker.id, event)
				return
			}
		}
		if messages > 0 {
			data := flow.KafkaFlowData{
				Data:        rows[:messages],
				Offset:      offset,
				PartitionID: worker.partitionID,
			}
			dataPut := dataflow.Put(&data, worker.kafkaReader.ctx)
			if dataPut > 0 {
				worker.SetOffsetInfo(offset+1, eof)
				gplog.Debug("worker %v put %v messages, nextOffset:%v,%s", worker.id, messages, offset+1, worker.kafkaReader.id)
			} else {
				//can not send data to channel any more as it is be closed
				break
			}
		} else if eof {
			worker.SetEOF(eof)
		}
	}
	gplog.Info("kafka reader %s:%v stop", worker.kafkaReader.id, worker.id)
	return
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
	FinishedWorkers  int
	Offsets          []kafka.TopicPartition
	DoneChan         chan bool
	metadataConsumer kafkaMetadataConsumer
	format           format.Format
	quitAtEOF        atom.Bool
	stop             atom.Bool
	closeLock        sync.Mutex
	encryption       bool
	properties       map[string]string
	closed           atom.Bool
}

// Done is true when all workers have finished
func (reader *KafkaReader) IsDone() bool {
	return reader.FinishedWorkers == len(reader.Workers)
}

func NewKafkaReader(config *kafkaconfig.Config, format format.Format, readerID string) *KafkaReader {
	reader := &KafkaReader{
		DoneChan: make(chan bool, 0),
		id:       readerID,
	}
	//only kafka has pollTimeout and pollBatchSize
	pollTimeout := config.Kafka.Poll.Timeout
	kafkaPollBatchsize := config.Kafka.Poll.BatchSize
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
		if k == "sasl.kerberos.kinit.cmd" && v == "" {
			v = "true"
		}
		configMap.SetKey(k, v)
		//	gplog.Debug("Reader set kafka property %s as %s", k, v)
	}
	//rdkafka default "enable.partition.eof" setting in latest version is changed from true to false
	//gpss message processing logic depend on the eof event, we need explicitly set this value in case
	//our librdkafka version need to be upgraded
	configMap.SetKey("enable.partition.eof", true)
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
	err = reader.setKafkaSecurity(configMap)
	if err != nil {
		return
	}
	reader.setKafkaProperties(configMap)
	consumer, err := kafka.NewConsumer(configMap)
	if err != nil {
		err = util.ErrWrapf(err, "failed to create kafka consumer: %s", reader.id)
		return
	}
	reader.metadataConsumer = consumer
	return
}

func (reader *KafkaReader) initWorkers() (err error) {
	reader.Workers = make([]ReadWorker, len(reader.Offsets))
	for _, part := range reader.Offsets {
		partitionID := part.Partition
		worker := &reader.Workers[partitionID]
		worker.id = int32(partitionID)
		worker.partitionID = int32(partitionID)
		//need initialize the offsets on starting or resuming
		worker.SetOffsetInfo(int64(part.Offset), false)
		worker.countTimeout = 0
		worker.pollTimeout = reader.PollTimeout
		if worker.pollTimeout <= 0 {
			return errors.New("initWorkers pollTimeout must > 0")
		}
		configMap := &kafka.ConfigMap{
			"bootstrap.servers":  reader.Broker,
			"session.timeout.ms": reader.SessionTimeOut,
			"enable.auto.commit": false,
		}
		err = reader.setKafkaSecurity(configMap)
		if err != nil {
			err = util.ErrWrap(err, "Failed to set kafka security")
			return
		}
		reader.setKafkaProperties(configMap)
		var consumer *kafka.LegacyConsumer
		consumer, err = kafka.NewLegacyBatchConsumer(configMap, reader.BatchSize)
		if err != nil {
			err = util.ErrWrap(err, "Failed to create kafka reader")
			return
		}
		worker.consumer = consumer

		err = worker.setPartition(part)
		if err != nil {
			err = util.ErrWrap(err, "Failed to set partition")
			return
		}
		worker.kafkaReader = reader
	}
	reader.StatusChan = make(chan readWorkerStatus)
	return
}

func (reader *KafkaReader) setKafkaSecurity(configMap *kafka.ConfigMap) error {
	if reader.encryption {
		if common.GpssConfig == nil {
			return errGpssConfigIsNil
		}
		// TODO(check gpss config by common function)
		gplog.Debug("Using ssl to connect to kafka %s,%s,%s,%s", common.GpssConfig.Certificate.CertFile,
			common.GpssConfig.Certificate.CAFile, common.GpssConfig.Certificate.KeyFile, reader.id)
		if common.GpssConfig.Certificate.CertFile == "" ||
			common.GpssConfig.Certificate.CAFile == "" ||
			common.GpssConfig.Certificate.KeyFile == "" {
			return errors.New("Missing Encryption in gpss config file")
		}

		configMap.SetKey("security.protocol", "ssl")
		configMap.SetKey("ssl.ca.location", common.GpssConfig.Certificate.CAFile)
		configMap.SetKey("ssl.certificate.location", common.GpssConfig.Certificate.CertFile)
		configMap.SetKey("ssl.key.location", common.GpssConfig.Certificate.KeyFile)
	}
	return nil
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
	if mode == EOF {
		reader.quitAtEOF.Store(true)
	} else {
		reader.stop.Store(true)
	}

	if reader.DataFlow != nil {
		reader.abortFunc()
	}
}

// GetKafkaOffsets is Used for getting partiiton and earliest offset from kafka
func (reader *KafkaReader) GetKafkaOffsets() (earliest []kafka.TopicPartition, latest []kafka.TopicPartition, err error) {
	topic := reader.Topic
	partitionMeta, err := reader.getPartitionsMetadata(brokerDial)
	if nil != err {
		return
	}

	for _, part := range partitionMeta {
		low, high, err1 := reader.metadataConsumer.QueryWatermarkOffsets(topic, part.ID, queryKafkaTimeoutMilisecond)
		if err1 != nil {
			err = util.ErrWrap(err1, ErrQueryWatermarkOffsets.Error())
			return
		}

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
	gplog.Debug("metadataConsumer OffsetsForTimes")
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
	metadata = topicMeta.Partitions
	gplog.Debug("reader: %v topic: %s has %d partitions", reader.id, topic, count)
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

func (reader *KafkaReader) waitReaderDone() {
	defer func() {
		reader.DataFlow.Close()
		//no need to check the channel done
		reader.DoneChan <- true
		reader.closed.Store(true)
	}()
	for {
		status := <-reader.StatusChan
		reader.FinishedWorkers++
		if status.err != nil {
			gplog.Error("Worker %d failed due to %+v, %s", status.id, status.err, reader.id)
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
	reader.stop.Store(false)
	for i := range reader.Workers {
		go (&reader.Workers[i]).workerStartRead(reader.DataFlow, reader.StatusChan, reader.format)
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
