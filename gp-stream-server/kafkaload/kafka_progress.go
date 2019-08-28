package kafkaload

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"strconv"
	"strings"
	"sync"
	"time"
)

type KafkaProgress struct {
	hs           *KafkaMetaStore
	records      []KafkaHistoryRecordV1
	engine       *ExternalTableEngine
	lastProgress *BatchProgress
	//wait batch done
	lock      sync.RWMutex
	progressC *sync.Cond
}

type BatchOffset struct {
	Beginning int64
	Ending    int64
}

type KafkaHistoryRecordV1 struct {
	StartTime   time.Time
	EndTime     time.Time
	BeginOffset int64
	EndOffset   int64
	PartitionID int32
}

type BatchProgress struct {
	InsertedRows int64
	RejectedRows int64
	Partitions   []KafkaHistoryRecordV1
}

func NewKafkaProgress(hs HistoryStore, engine *ExternalTableEngine) *KafkaProgress {
	progress := &KafkaProgress{
		hs:     hs.(*KafkaMetaStore),
		engine: engine,
	}
	progress.lastProgress = &BatchProgress{}
	progress.records = make([]KafkaHistoryRecordV1, 0)
	progress.progressC = sync.NewCond(progress.lock.RLocker())
	return progress
}

func (progress *KafkaProgress) getProgressRecords(start, end string) []KafkaHistoryRecordV1 {
	progress.records = progress.records[:0]
	var offset BatchOffset
	startTime, _ := time.Parse(PGTimestampFormat, start)
	endTime, _ := time.Parse(PGTimestampFormat, end)
	for partition, endOffset := range progress.hs.nextInsertOffset {
		offset.Beginning = progress.hs.firstInsertOffset[partition]
		offset.Ending = progress.hs.nextInsertOffset[partition]
		if offset.Beginning <= endOffset {
			progress.records = append(progress.records, KafkaHistoryRecordV1{
				StartTime:   startTime,
				EndTime:     endTime,
				BeginOffset: offset.Beginning,
				EndOffset:   offset.Ending,
				PartitionID: partition,
			})
		}
	}
	return progress.records
}

func (progress *KafkaProgress) RecordProgressForBatch(start, end string, insertedRows int64) {
	//FIXME:it is not a good idea to get rejected rows from gpdb, we can record it in batch
	progress.lock.Lock()
	defer progress.lock.Unlock()
	rejected := progress.engine.GetRejected(start, end)

	progressNew := progress.lastProgress
	//get the metadata progress info, need to use other struct instead of records
	records := progress.getProgressRecords(start, end)
	progressNew.Partitions = records
	progressNew.InsertedRows = insertedRows
	progressNew.RejectedRows = rejected
	progress.lastProgress = progressNew
	progress.progressC.Broadcast()
}

func (progress *KafkaProgress) ReadProgress() interface{} {
	progress.progressC.L.Lock()
	defer progress.progressC.L.Unlock()
	progress.progressC.Wait()
	return progress.lastProgress
}

func (progress *KafkaProgress) EndProgress() {

	progress.progressC.L.Lock()
	defer progress.progressC.L.Unlock()
	progress.lastProgress = nil
	progress.progressC.Broadcast()
}

func (progress *KafkaProgress) Report() {

	topic := progress.hs.config.Kafka.Input.Source.Topic
	broker := progress.hs.config.Kafka.Input.Source.Brokers
	gplog.Info("Broker: %v", broker)
	gplog.Info("Topic: %v", topic)
	for partition, offset := range progress.hs.nextInsertOffset {
		gplog.Info("Partition %v at offset %v", partition, offset-1)
	}
}

//used by command_progress.go
func (record *KafkaHistoryRecordV1) Format() string {
	return fmt.Sprintf("%v\t%v\t%v\t%v\t%v", record.PartitionID,
		record.StartTime.Format(time.RFC3339), record.EndTime.Format(time.RFC3339),
		record.BeginOffset, record.EndOffset)
}

func NewKafkaHistoryRecordV1(record string) *KafkaHistoryRecordV1 {
	parts := strings.Split(record, "\t")
	if len(parts) != 5 {
		return nil
	}
	var r KafkaHistoryRecordV1

	p, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil
	}
	r.PartitionID = int32(p)

	r.StartTime, err = time.Parse(time.RFC3339, parts[1])
	if err != nil {
		return nil
	}

	r.EndTime, err = time.Parse(time.RFC3339, parts[2])
	if err != nil {
		return nil
	}

	r.BeginOffset, err = strconv.ParseInt(parts[3], 0, 64)
	if err != nil {
		return nil
	}

	r.EndOffset, err = strconv.ParseInt(parts[4], 0, 64)
	if err != nil {
		return nil
	}

	return &r
}
