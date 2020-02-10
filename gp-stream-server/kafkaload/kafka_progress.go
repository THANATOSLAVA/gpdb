package kafkaload

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/server/engine"
)

type KafkaProgress struct {
	hs         *KafkaMetaStore
	records    []ProgressRecord
	loadengine engine.LoadEngine
	// TODO:
	// Currently we only save progress for last batch, if gpss finished two
	// or more batches before next progress read request, everyone except
	// the last progress is lost. Change this to a buffer/queue to reduce
	// the possibility of lost progress information.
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

type ProgressRecord struct {
	KafkaHistoryRecordV1
	MsgSize int64
}

type BatchProgress struct {
	InsertedRows int64
	RejectedRows int64
	Partitions   []ProgressRecord
}

func NewKafkaProgress(hs HistoryStore, loadengine engine.LoadEngine) *KafkaProgress {
	progress := &KafkaProgress{
		hs:         hs.(*KafkaMetaStore),
		loadengine: loadengine,
	}
	progress.lastProgress = &BatchProgress{}
	progress.records = make([]ProgressRecord, 0)
	progress.progressC = sync.NewCond(progress.lock.RLocker())
	return progress
}

func (progress *KafkaProgress) getProgressRecords(start, end string) []ProgressRecord {
	progress.records = progress.records[:0]
	var offset BatchOffset
	startTime, _ := time.Parse(PGTimestampFormat, start)
	endTime, _ := time.Parse(PGTimestampFormat, end)
	for partition, endOffset := range progress.hs.nextInsertOffset {
		offset.Beginning = progress.hs.firstInsertOffset[partition]
		offset.Ending = progress.hs.nextInsertOffset[partition]
		if offset.Beginning <= endOffset {
			progress.records = append(progress.records, ProgressRecord{
				KafkaHistoryRecordV1: KafkaHistoryRecordV1{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: offset.Beginning,
					EndOffset:   offset.Ending,
					PartitionID: partition},
				MsgSize: progress.hs.partitionMsgSize[partition]})
		}
	}
	return progress.records
}

func (progress *KafkaProgress) RecordProgressForBatch(start, end string, insertedRows int64) (err error) {
	//FIXME:it is not a good idea to get rejected rows from gpdb, we can record it in batch
	progress.lock.Lock()
	defer progress.lock.Unlock()
	rejected, err := progress.loadengine.GetRejected(start, end)
	if err != nil {
		return
	}
	//get the metadata progress info, need to use other struct instead of records
	records := progress.getProgressRecords(start, end)
	progressNew := &BatchProgress{
		Partitions:   records,
		InsertedRows: insertedRows,
		RejectedRows: rejected,
	}
	progress.lastProgress = progressNew
	progress.progressC.Broadcast()
	return
}

func (progress *KafkaProgress) ReadProgress() *BatchProgress {
	progress.progressC.L.Lock()
	defer progress.progressC.L.Unlock()
	if progress.lastProgress == nil {
		return nil
	}
	progress.progressC.Wait()
	return progress.lastProgress
}

func (progress *KafkaProgress) EndProgress() {
	progress.lock.Lock()
	defer progress.lock.Unlock()
	progress.lastProgress = nil
	progress.progressC.Broadcast()
}

func (progress *KafkaProgress) Report() {
	topic := progress.hs.config.Kafka.Source.Topic
	broker := progress.hs.config.Kafka.Source.Brokers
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

//the kafka progressRecord now still reuse all historyRecord fields plus with it's specific one
//we need to solve the dependency problem when history record is no more adaptive
func newKafkaHistoryRecordV1(record string) (*KafkaHistoryRecordV1, int64) {
	parts := strings.Fields(record)
	//for compatibility
	if len(parts) != 5 && len(parts) != 6 && len(parts) != 7 {
		return nil, -1
	}
	var r KafkaHistoryRecordV1

	p, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, -1
	}
	r.PartitionID = int32(p)

	r.StartTime, err = time.Parse(time.RFC3339, parts[1])
	if err != nil {
		return nil, -1
	}

	r.EndTime, err = time.Parse(time.RFC3339, parts[2])
	if err != nil {
		return nil, -1
	}

	r.BeginOffset, err = strconv.ParseInt(parts[3], 0, 64)
	if err != nil {
		return nil, -1
	}

	r.EndOffset, err = strconv.ParseInt(parts[4], 0, 64)
	if err != nil {
		return nil, -1
	}

	if len(parts) != 6 {
		return &r, -1
	}
	msgSize, err := strconv.ParseInt(parts[5], 0, 64)
	if err != nil {
		return &r, -1
	}
	return &r, msgSize
}

func NewKafkaProgressRecord(record string) *ProgressRecord {
	historyRecordV1, msgSize := newKafkaHistoryRecordV1(record)
	if historyRecordV1 == nil {
		return nil
	}
	return &ProgressRecord{
		KafkaHistoryRecordV1: *historyRecordV1,
		MsgSize:              msgSize,
	}
}

type ProcessRecordNoPartition struct {
	StartTime       time.Time
	EndTime         time.Time
	MsgNum          int64
	MsgSize         int64
	InsertedRecords int64
	RejectedRecords int64
}

func NewProgressRecordWithoutPartition(record string) *ProcessRecordNoPartition {
	parts := strings.Fields(record)
	//for compatibility
	if len(parts) != 6 && len(parts) != 7 {
		return nil
	}
	var r ProcessRecordNoPartition
	var err error
	r.StartTime, err = time.Parse(time.RFC3339, parts[0])
	if err != nil {
		return nil
	}

	r.EndTime, err = time.Parse(time.RFC3339, parts[1])
	if err != nil {
		return nil
	}

	r.MsgNum, err = strconv.ParseInt(parts[2], 0, 64)
	if err != nil {
		return nil
	}

	r.MsgSize, err = strconv.ParseInt(parts[3], 0, 64)
	if err != nil {
		return nil
	}

	r.InsertedRecords, err = strconv.ParseInt(parts[4], 0, 64)
	if err != nil {
		return nil
	}

	r.RejectedRecords, err = strconv.ParseInt(parts[5], 0, 64)
	if err != nil {
		return nil
	}

	return &r

}
