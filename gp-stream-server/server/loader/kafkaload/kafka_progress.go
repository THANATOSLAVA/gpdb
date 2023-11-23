package kafkaload

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const progressBufferSize = 50

// KafkaProgress provides kafka progress operation
type KafkaProgress struct {
	services.JobLogger

	hs      *KafkaHistoryStore
	buf     *recordBuffer
	plogger gpss.Logger // maybe it will use another output
	running bool        // initial to be true, set to false after EndProgress()
}

// NewKafkaProgress returns a new instance of KafkaProgress.
func NewKafkaProgress(hs *KafkaHistoryStore, plogger gpss.Logger) *KafkaProgress {
	p := &KafkaProgress{
		hs:      hs,
		buf:     newRecordBuffer(),
		plogger: plogger,
		running: true,
	}
	p.buf.goRun() // init buffer streaming
	return p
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
	MsgSize  int64
	MsgCount int64
}

type BatchProgress struct {
	InsertedRows int64
	RejectedRows int64
	Partitions   []ProgressRecord
}

func (progress *KafkaProgress) getTransferred() int64 {
	var total int64
	for _, count := range progress.hs.partitionMsgCount {
		total += count
	}
	return total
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
				MsgSize:  progress.hs.partitionMsgSize[partition],
				MsgCount: progress.hs.partitionMsgCount[partition]})
		}
	}
	return records
}

// progressMessage is message for progress
type progressMessage struct {
	batchID        int64
	startTime      string
	endTime        string
	totalByte      int64  // to be computed
	speed          string // to be computed
	totalReadCount int64  // computed by records or assigned by transferred?
	insertedRows   int64
	rejectedRows   int64
	totalRows      int64

	records []ProgressRecord // used to compute
}

func newProgressMessage(batchID int64, startTime, endTime string, totalReadCount, insertedRows, rejectedRows int64) *progressMessage {
	pm := &progressMessage{
		batchID:        batchID,
		startTime:      startTime,
		endTime:        endTime,
		totalReadCount: totalReadCount,
		insertedRows:   insertedRows,
		rejectedRows:   rejectedRows,
	}
	return pm
}

func (pm *progressMessage) string() string {
	pm.compute()
	return fmt.Sprintf("%d,%s,%s,%d,%s/sec,%d,%d,%d,%d", pm.batchID, pm.startTime, pm.endTime, pm.totalByte, pm.speed, pm.totalReadCount, pm.insertedRows, pm.rejectedRows, pm.totalRows)
}

func (pm *progressMessage) compute() {
	for _, r := range pm.records {
		pm.totalByte += r.MsgSize
	}
	var transferSpeed float64
	var interval int64
	startTime, e1 := time.Parse(gpss.DBTimeFormat, pm.startTime)
	endTime, e2 := time.Parse(gpss.DBTimeFormat, pm.endTime)
	if e1 == nil && e2 == nil {
		interval = endTime.Sub(startTime).Nanoseconds()
	}
	if interval > 0 {
		transferSpeed = float64(pm.totalByte) / float64(interval) * 1e9
	}
	// transform time format
	pm.startTime = startTime.Format(gpss.DateTimeStampFormat)
	pm.endTime = endTime.Format(gpss.DateTimeStampFormat)
	pm.speed = util.ByteFormat(transferSpeed).String()
	// compute total rows
	pm.totalRows = pm.insertedRows + pm.rejectedRows
}

// RecordProgressForBatch records progress message to log and buffer
func (progress *KafkaProgress) RecordProgressForBatch(pm *progressMessage) (err error) {
	records := progress.getProgressRecords(pm.startTime, pm.endTime)
	pm.records = records
	progress.plogger.Info(pm.string())
	p := &BatchProgress{
		Partitions:   records,
		InsertedRows: pm.insertedRows,
		RejectedRows: pm.rejectedRows,
	}
	progress.buf.write(p)
	return
}

func (progress *KafkaProgress) Subscribe(ctx context.Context) (<-chan *BatchProgress, error) {
	if progress.running == false {
		// make a fake channel if job is stopped
		var emptyCh = make(chan *BatchProgress)
		close(emptyCh)
		return emptyCh, nil
	}
	return progress.buf.subscribe(ctx)
}

func (progress *KafkaProgress) EndProgress() {
	progress.buf.close()
	progress.plogger.CloseLogger()
	progress.running = false
}

func (progress *KafkaProgress) Report() {
	topic := progress.hs.config.Source.Topic
	broker := progress.hs.config.Source.Brokers
	progress.Infof("Broker: %v", broker)
	progress.Infof("Topic: %v", topic)
	for partition, offset := range progress.hs.nextInsertOffset {
		progress.Infof("Partition %v at offset %v", partition, offset-1)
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

// the kafka progressRecord now still reuse all historyRecord fields plus with its specific one
// we need to solve the dependency problem when history record is no more adaptive
func newKafkaHistoryRecordV1(record string) (*KafkaHistoryRecordV1, int64) {
	parts := strings.Fields(record)
	//for compatibility
	// 7 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset
	// 8 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset, MsgSize
	// 9 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset, MsgSize, Speed
	if len(parts) != 7 && len(parts) != 8 && len(parts) != 9 {
		fmt.Printf("invalid record parts count: %d\n", len(parts))
		return nil, -1
	}
	var r KafkaHistoryRecordV1

	p, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil, -1
	}
	r.PartitionID = int32(p)

	startTime := strings.Join(parts[1:3], " ")
	r.StartTime, err = time.Parse(gpss.DateTimeStampFormat, startTime)
	if err != nil {
		return nil, -1
	}

	endTime := strings.Join(parts[3:5], " ")
	r.EndTime, err = time.Parse(gpss.DateTimeStampFormat, endTime)
	if err != nil {
		return nil, -1
	}

	r.BeginOffset, err = strconv.ParseInt(parts[5], 0, 64)
	if err != nil {
		return nil, -1
	}

	r.EndOffset, err = strconv.ParseInt(parts[6], 0, 64)
	if err != nil {
		return nil, -1
	}

	if len(parts) != 8 {
		return &r, -1
	}
	msgSize, err := strconv.ParseInt(parts[7], 0, 64)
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
	// 8 parts: startTime[0,1], endTime[2,3], MsgNum, MsgSize, InsertedRecords, RejectedRecords
	// 9 parts: startTime[0,1], endTime[2,3], MsgNum, MsgSize, InsertedRecords, RejectedRecords, Speed
	if len(parts) != 8 && len(parts) != 9 {
		fmt.Printf("invalid record parts count: %d\n", len(parts))
		return nil
	}
	var r ProcessRecordNoPartition
	var err error
	defer func() {
		if err != nil {
			fmt.Printf("parse record with error: %v", err)
		}
	}()

	startTime := strings.Join(parts[0:2], " ")
	r.StartTime, err = time.Parse(gpss.DateTimeStampFormat, startTime)
	if err != nil {
		return nil
	}
	endTime := strings.Join(parts[2:4], " ")
	r.EndTime, err = time.Parse(gpss.DateTimeStampFormat, endTime)
	if err != nil {
		return nil
	}

	r.MsgNum, err = strconv.ParseInt(parts[4], 0, 64)
	if err != nil {
		return nil
	}

	r.MsgSize, err = strconv.ParseInt(parts[5], 0, 64)
	if err != nil {
		return nil
	}

	r.InsertedRecords, err = strconv.ParseInt(parts[6], 0, 64)
	if err != nil {
		return nil
	}

	r.RejectedRecords, err = strconv.ParseInt(parts[7], 0, 64)
	if err != nil {
		return nil
	}

	return &r

}
