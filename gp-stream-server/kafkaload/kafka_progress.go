package kafkaload

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

const progressBufferSize = 50

// KafkaProgress provides kafka progress operation
type KafkaProgress struct {
	hs  *KafkaMetaStore
	buf *recordBuffer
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

// NewKafkaProgress returns a new instance of KafkaProgress.
func NewKafkaProgress(hs HistoryStore) *KafkaProgress {
	p := &KafkaProgress{
		hs:  hs.(*KafkaMetaStore),
		buf: newRecordBuffer(),
	}
	p.buf.goRun() // init buffer streaming
	return p
}

func (progress *KafkaProgress) getProgressRecords(start, end string) []ProgressRecord {
	records := make([]ProgressRecord, 0)
	var offset BatchOffset
	startTime, _ := time.Parse(PGTimestampFormat, start)
	endTime, _ := time.Parse(PGTimestampFormat, end)
	for partition, endOffset := range progress.hs.nextInsertOffset {
		offset.Beginning = progress.hs.firstInsertOffset[partition]
		offset.Ending = progress.hs.nextInsertOffset[partition]
		if offset.Beginning <= endOffset {
			records = append(records, ProgressRecord{
				KafkaHistoryRecordV1: KafkaHistoryRecordV1{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: offset.Beginning,
					EndOffset:   offset.Ending,
					PartitionID: partition},
				MsgSize: progress.hs.partitionMsgSize[partition]})
		}
	}
	return records
}

func (progress *KafkaProgress) RecordProgressForBatch(start, end string, insertedRows int64, rejectedRows int64) (err error) {
	records := progress.getProgressRecords(start, end)
	p := &BatchProgress{
		Partitions:   records,
		InsertedRows: insertedRows,
		RejectedRows: rejectedRows,
	}
	progress.buf.write(p)
	return
}

func (progress *KafkaProgress) Subscribe(ctx context.Context) (<-chan *BatchProgress, error) {
	return progress.buf.subscribe(ctx)
}

func (progress *KafkaProgress) EndProgress() {
	progress.buf.close()
}

func (progress *KafkaProgress) Report() {
	topic := progress.hs.config.Source.Topic
	broker := progress.hs.config.Source.Brokers
	gplog.Info("Broker: %v", broker)
	gplog.Info("Topic: %v", topic)
	for partition, offset := range progress.hs.nextInsertOffset {
		gplog.Info("Partition %v at offset %v", partition, offset-1)
	}
}

// recordBuffer handles read and write operations of BatchProgress.
// It never blocks the write operation for a long time.
type recordBuffer struct {
	in        chan *BatchProgress // write to this channel from outside
	listeners map[*listener]bool
	l         sync.Mutex
}

func newRecordBuffer() *recordBuffer {
	return &recordBuffer{
		in:        make(chan *BatchProgress, progressBufferSize),
		listeners: make(map[*listener]bool),
		l:         sync.Mutex{},
	}
}

// goRun reads from in channel and broadcast the event.
func (r *recordBuffer) goRun() {
	go func() {
		for v := range r.in {
			r.broadcast(v)
		}
		r.unsubscribeAll()
	}()
}

func (r *recordBuffer) write(bp *BatchProgress) {
	r.in <- bp
}

func (r *recordBuffer) close() {
	close(r.in)
}

func (r *recordBuffer) subscribe(ctx context.Context) (<-chan *BatchProgress, error) {
	l := newListener()
	r.l.Lock()
	r.listeners[l] = true
	r.l.Unlock()
	go func() {
		<-ctx.Done()
		r.l.Lock()
		r.unsubscribe(l)
		r.l.Unlock()
	}()
	return l.ch, nil
}

func (r *recordBuffer) unsubscribe(l *listener) {
	if _, ok := r.listeners[l]; ok {
		close(l.ch)
		delete(r.listeners, l)
	}
}

func (r *recordBuffer) unsubscribeAll() {
	r.l.Lock()
	defer r.l.Unlock()
	for l := range r.listeners {
		r.unsubscribe(l)
	}
}

// notify listeners
func (r *recordBuffer) broadcast(record *BatchProgress) {
	r.l.Lock()
	defer r.l.Unlock()
	for l := range r.listeners {
		if !l.update(record) {
			r.unsubscribe(l)
		}
	}
}

type listener struct {
	ch chan *BatchProgress
}

func newListener() *listener {
	return &listener{
		ch: make(chan *BatchProgress, progressBufferSize),
	}
}

// push a message to listener
// if it's full, it will close the channel
func (l *listener) update(record *BatchProgress) bool {
	select {
	case l.ch <- record:
		return true
	default:
		return false
	}
}

// TODO:
// codes below are only for testing
// should be removed here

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
