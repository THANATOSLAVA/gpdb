package common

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
const PGTimestampFormat = "2006-01-02 15:04:05.999-07"

type StreamProgress struct {
	services.JobLogger

	Hs      HistoryStore
	Buf     *RecordBuffer
	Plogger gpss.Logger // maybe it will use another output
	Running bool        // initial to be true, set to false after EndProgress()
}

// NewStreamProgress returns a new instance of StreamProgress.
func NewStreamProgress(hs HistoryStore, plogger gpss.Logger) *StreamProgress {
	p := &StreamProgress{
		Hs:      hs,
		Buf:     NewRecordBuffer(),
		Plogger: plogger,
		Running: true,
	}
	p.Buf.GoRun() // init buffer streaming
	return p
}

func (progress *StreamProgress) Report() {
	progress.Hs.Report(progress.Plogger)
}

func (progress *StreamProgress) ResetHistoryRecord() {
	progress.Hs.Reset()
}

func (progress *StreamProgress) Subscribe(ctx context.Context) (<-chan *BatchProgress, error) {
	if !progress.Running {
		// make a fake channel if job is stopped
		var emptyCh = make(chan *BatchProgress)
		close(emptyCh)
		return emptyCh, nil
	}
	return progress.Buf.Subscribe(ctx)
}

func (progress *StreamProgress) EndProgress() {
	progress.Buf.Close()
	progress.Plogger.CloseLogger()
	progress.Running = false
}

func (progress *StreamProgress) GetTransferred() int64 {
	return progress.Hs.GetTotalMsgs()
}

func (progress *StreamProgress) getProgressRecords(start, end string) []ProgressRecord {
	startTime, _ := time.Parse(PGTimestampFormat, start)
	endTime, _ := time.Parse(PGTimestampFormat, end)
	return progress.Hs.GetRecord(startTime, endTime)
}

// RecordProgressForBatch records progress message to log and buffer
func (progress *StreamProgress) RecordProgressForBatch(pm *ProgressMessage) (err error) {
	records := progress.getProgressRecords(pm.startTime, pm.endTime)
	pm.records = records
	progress.Plogger.Debug(pm.String())
	p := &BatchProgress{
		Partitions:   records,
		InsertedRows: pm.insertedRows,
		RejectedRows: pm.rejectedRows,
	}
	progress.Buf.Write(p)
	return
}

// HistoryStore is the interface to get progress information.
type HistoryStore interface {
	GetRecord(startTime, endTime time.Time) []ProgressRecord
	GetTotalMsgs() int64
	Report(plogger gpss.Logger)
	Reset()
}

type BatchProgress struct {
	InsertedRows int64
	RejectedRows int64
	Partitions   []ProgressRecord
}

type JobHistoryRecordV1 struct {
	StartTime   time.Time
	EndTime     time.Time
	BeginOffset int64
	EndOffset   int64
	PartitionID int32 // Always zero for RabbitMQ Queue and Stream
}

type ProgressRecord struct {
	JobHistoryRecordV1
	MsgSize  int64
	MsgCount int64
}

// ProgressMessage is the message for progress
type ProgressMessage struct {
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

func NewProgressMessage(batchID int64, startTime, endTime string, totalReadCount, insertedRows, rejectedRows int64) *ProgressMessage {
	pm := &ProgressMessage{
		batchID:        batchID,
		startTime:      startTime,
		endTime:        endTime,
		totalReadCount: totalReadCount,
		insertedRows:   insertedRows,
		rejectedRows:   rejectedRows,
	}
	return pm
}

func (pm *ProgressMessage) String() string {
	pm.compute()
	return fmt.Sprintf("%d,%s,%s,%d,%s/sec,%d,%d,%d,%d", pm.batchID, pm.startTime, pm.endTime, pm.totalByte, pm.speed, pm.totalReadCount, pm.insertedRows, pm.rejectedRows, pm.totalRows)
}

func (pm *ProgressMessage) compute() {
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

func (pm *ProgressMessage) GetStartTime() string {
	return pm.startTime
}

func (pm *ProgressMessage) GetEndTime() string {
	return pm.endTime
}
func (pm *ProgressMessage) SetRecords(records []ProgressRecord) {
	pm.records = records
}

func (pm *ProgressMessage) GetInsertRows() int64 {
	return pm.insertedRows
}

func (pm *ProgressMessage) GetRejectedRows() int64 {
	return pm.rejectedRows
}

// KReporter is an interface which has a Report method for kafka.
// the name Reporter has been occupied by Ginkgo :(
type KReporter interface {
	Report()
}

// RecordBuffer handles read and write operations of BatchProgress.
// It never blocks the write operation for a long time.
type RecordBuffer struct {
	in        chan *BatchProgress // write to this channel from outside
	listeners map[*listener]bool
	l         sync.Mutex
}

func NewRecordBuffer() *RecordBuffer {
	return &RecordBuffer{
		in:        make(chan *BatchProgress, progressBufferSize),
		listeners: make(map[*listener]bool),
		l:         sync.Mutex{},
	}
}

// GoRun reads from in channel and broadcast the event.
func (r *RecordBuffer) GoRun() {
	go func() {
		for v := range r.in {
			r.broadcast(v)
		}
		r.unsubscribeAll()
	}()
}

func (r *RecordBuffer) unsubscribeAll() {
	r.l.Lock()
	defer r.l.Unlock()
	for l := range r.listeners {
		r.unsubscribe(l)
	}
}

func (r *RecordBuffer) Subscribe(ctx context.Context) (<-chan *BatchProgress, error) {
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

func (r *RecordBuffer) unsubscribe(l *listener) {
	if _, ok := r.listeners[l]; ok {
		close(l.ch)
		delete(r.listeners, l)
	}
}

// notify listeners
func (r *RecordBuffer) broadcast(record *BatchProgress) {
	r.l.Lock()
	defer r.l.Unlock()
	for l := range r.listeners {
		if !l.update(record) {
			r.unsubscribe(l)
		}
	}
}

func (r *RecordBuffer) Write(bp *BatchProgress) {
	r.in <- bp
}

func (r *RecordBuffer) Close() {
	close(r.in)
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

type BatchOffset struct {
	Beginning int64
	Ending    int64
}

// progress log name related
const (
	ProgressLogPrefix = "progress"
	JobIdRuneLen      = 8
	UnknownName       = "jobname"
	UnknownID         = "jobID"
)

func ComposeProgressName(jobName, jobID string) string {
	if "" == jobName {
		jobName = UnknownName
	}
	if "" == jobID {
		jobID = UnknownID
	}
	var plogName = make([]string, 0)

	rid := []rune(jobID)
	idLen := JobIdRuneLen
	if len(rid) < JobIdRuneLen {
		idLen = len(rid)
	}
	id := string(rid[:idLen])
	plogName = append(plogName, ProgressLogPrefix)
	plogName = append(plogName, jobName)
	plogName = append(plogName, id)
	return strings.Join(plogName, "_")
}

// TODO:
// codes below are only for testing
// should be removed here

// the kafka progressRecord now still reuse all historyRecord fields plus with its specific one
// we need to solve the dependency problem when history record is no more adaptive
func newKafkaHistoryRecordV1(record string) (*JobHistoryRecordV1, int64) {
	parts := strings.Fields(record)
	//for compatibility
	// 7 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset
	// 8 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset, MsgSize
	// 9 parts: PartitionID, startTime[1,2], endTime[3,4], BeginOffset, EndOffset, MsgSize, Speed
	if len(parts) != 7 && len(parts) != 8 && len(parts) != 9 {
		fmt.Printf("invalid record parts count: %d\n", len(parts))
		return nil, -1
	}
	var r JobHistoryRecordV1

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
		JobHistoryRecordV1: *historyRecordV1,
		MsgSize:            msgSize,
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
