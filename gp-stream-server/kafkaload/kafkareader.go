package kafkaload

import (
	"strconv"
	"strings"
	"sync"

	"github.com/pivotal/gp-stream-server/utils/flow"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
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
	GetMetadata(*string, bool, int) (*kafka.Metadata, error)
	QueryWatermarkOffsets(topic string, partition int32, timeoutMs int) (low, high int64, err error)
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
		for i := range events {
			switch event := events[i].(type) {
			case *kafka.Message:
				rows[messages] = format.FormatData(event.Key, event.Value)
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
			dataPut := dataflow.Put(&data)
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
	id               string
	Broker           string
	Topic            string
	Group            int
	SessionTimeOut   int
	BatchSize        int
	PollTimeout      int
	Workers          []ReadWorker
	DataFlow         flow.PutFlow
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

	forceResetEarliest bool
	forceResetLatest   bool
	closed             bool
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

func (reader *KafkaReader) Init(quitAtEOF, forceResetEarliest, forceResetLatest bool, dbOffsets interface{}) {
	reader.QuitAtEOF = quitAtEOF
	reader.forceResetEarliest = forceResetEarliest
	reader.forceResetLatest = forceResetLatest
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

	reader.initKafkaReaderOffsets(dbOffsets.([]kafka.TopicPartition))
	reader.initWorkers()
}

func (reader *KafkaReader) initKafkaReaderOffsets(dbOffsets []kafka.TopicPartition) {
	//partition in dbOffsets can be of any order, even missing some partition
	//if it doen't have any message. Make a map using partition ID for
	//modification later.
	dbOffsetsMap := make(map[int32]*kafka.TopicPartition)
	for i := range dbOffsets {
		p := &dbOffsets[i]
		dbOffsetsMap[p.Partition] = p
	}

	earliest, latest := reader.GetKafkaOffsets()
	gplog.Debug("earliest: %v", earliest)
	gplog.Debug("latest: %v", latest)
	// offsets is empty,fetch earliest offsets from kafka
	if len(dbOffsets) == 0 {
		gplog.Debug("Partition offset is earliest ")
		reader.Offsets = earliest
	} else {
		for i, p := range earliest {
			partition, ok := dbOffsetsMap[p.Partition]
			if ok {
				expect := partition.Offset
				if expect < p.Offset {
					if reader.forceResetEarliest {
						partition.Offset = earliest[i].Offset
					} else if reader.forceResetLatest {
						partition.Offset = latest[i].Offset
					} else {
						gplog.FatalOnError(errors.Errorf("job:%s,Offset gap detected, last load offset is %v, but earliest available is %v", reader.id, expect, earliest), "")
					}
				}
			} else {
				gplog.Info("New partition detected: %v", p.Partition)
				dbOffsets = append(dbOffsets, p)
			}
		}
		reader.Offsets = dbOffsets
	}
	if reader.Offsets == nil || len(reader.Offsets) == 0 {
		gplog.FatalOnError(errors.Errorf("Failed to get offset data for topic:%s", reader.Topic), "")
	}
	gplog.Debug("offsets: %v", reader.Offsets)
}

func (reader *KafkaReader) initWorkers() {
	reader.Workers = make([]ReadWorker, len(reader.Offsets))
	for i, part := range reader.Offsets {
		worker := &reader.Workers[i]
		worker.id = int32(i)
		worker.PartitionID = int32(part.Partition)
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
		reader.DataFlow.AbortPut()
	}
}

//Used for getting partiiton and earliest offset from kafka

func (reader *KafkaReader) GetKafkaOffsets() ([]kafka.TopicPartition, []kafka.TopicPartition) {
	defer reader.metadataConsumer.Close()
	timeout := 2000
	topic := reader.Topic
	var partitionMeta []kafka.PartitionMetadata

	meta, err := reader.metadataConsumer.GetMetadata(&topic, false, timeout)
	gplog.FatalOnError(err, "Failed to get kafka meta data ,%s", reader.id)
	topicMeta, ok := meta.Topics[topic]
	if !ok {
		gplog.Fatal(errors.Errorf("Failed to get partition meta data for topic:%s for %s", topic, reader.id), "")
	}
	gplog.Debug("meta: %v", topicMeta)
	if len(topicMeta.Partitions) == 0 {
		gplog.Fatal(errors.Errorf("Topic %s does not exist for %s", topic, reader.id), "")
	} else {
		partitionMeta = topicMeta.Partitions
	}
	gplog.Debug("partition num=%d ,%s", len(partitionMeta), reader.id)

	earliest := []kafka.TopicPartition{}
	latest := []kafka.TopicPartition{}
	for _, part := range partitionMeta {
		low, high, err := reader.metadataConsumer.QueryWatermarkOffsets(topic, part.ID, timeout)
		gplog.FatalOnError(err, "Failed to QueryWatermarkOffsets,%s", reader.id)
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
