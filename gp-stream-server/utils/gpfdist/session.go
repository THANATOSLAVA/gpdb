package gpfdist

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pkg/errors"
)

var _ Session = (*ReadSession)(nil)
var _ Session = (*WriteSession)(nil)

// Session corresponds to a read/write operation of a readable/writable external table
type Session interface {
	Key() string
	GetInput() interface{}
	GetOutput() interface{}
	SetInput(input interface{})
	SetOutput(output interface{})
	GetContext() context.Context
	SetContext(context.Context)
}

type BaseSession struct {
	services.JobLogger
	mu  sync.RWMutex
	key string
	ctx context.Context
}

func (s *BaseSession) Key() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.key
}

func (s *BaseSession) GetContext() context.Context {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ctx
}

func (s *BaseSession) SetContext(ctx context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctx = ctx
}

// ReadSession corresponds to a read operation of a readable external table
type ReadSession struct {
	BaseSession
	inputFlow flow.GetFlow
	// this is used only for s3 read job currently
	inputString string

	metric *flow.GpfdistMetric
}

func (s *ReadSession) GetInput() interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.inputFlow != nil {
		return s.inputFlow
	}
	return s.inputString
}

func (s *ReadSession) GetOutput() interface{} {
	panic("unsupported operation")
}

func (s *ReadSession) SetInput(input interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch in := input.(type) {
	case string:
		s.inputString = in
	case flow.GetFlow:
		s.inputFlow = in
	default:
		panic(fmt.Sprintf("unsupported input for read session:%v\n", in))
	}
}

func (s *ReadSession) SetOutput(output interface{}) {
	panic("unsupported operation")
}

func (s *ReadSession) Metric() *flow.GpfdistMetric {
	return s.metric
}

type segment struct {
	active   bool
	sequence int64
}

type writeRequest struct {
	done          bool
	transactionId string
	commandId     string
	scanCounter   string
	segmentCount  int
	segmentId     int
	sequence      int64
}

// WriteSession corresponds to a write operation of a writable external table
type WriteSession struct {
	BaseSession
	outputFlow         flow.PutFlow
	transactionId      string
	commandId          string
	scanCounter        string
	segments           []segment
	activeSegmentCount int
	lastActiveTime     time.Time
}

func (s *WriteSession) GetInput() interface{} {
	panic("unsupported operation")
}

func (s *WriteSession) GetOutput() interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.outputFlow
}

func (s *WriteSession) SetInput(input interface{}) {
	panic("unsupported operation")
}

func (s *WriteSession) SetOutput(output interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch out := output.(type) {
	case flow.PutFlow:
		s.outputFlow = out
	default:
		panic(fmt.Sprintf("unsupported output for write session:%v\n", out))
	}
}

func (s *WriteSession) UpdateSession(request writeRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastActiveTime = time.Now()
	if s.activeSegmentCount == -1 {
		// this is the first request related to current session
		s.transactionId = request.transactionId
		s.commandId = request.commandId
		s.scanCounter = request.scanCounter
		s.segments = make([]segment, request.segmentCount)
		s.segments[request.segmentId].active = true
		s.segments[request.segmentId].sequence = request.sequence
		s.activeSegmentCount = 1
		s.Infof("initialize session with first write request:%v", request)
		return nil
	}

	// <transactionId,commandId,scanCounter> should keep consistent, warn if not consistent to find bugs...
	if s.transactionId != request.transactionId || s.commandId != request.commandId || s.scanCounter != request.scanCounter {
		s.Warnf("session id differs with request id, session key:%s, session id:<%s,%s,%s>, request id:<%s,%s,%s>",
			s.key, s.transactionId, s.commandId, s.scanCounter, request.transactionId, request.commandId, request.scanCounter)
	}

	// it is a teardown request
	if request.done {
		s.Infof("teardown request received:%v", request)
		if s.segments[request.segmentId].active {
			s.segments[request.segmentId].active = false
			s.activeSegmentCount--
			s.Infof("toggle segment %d to inactive", request.segmentId)
			if s.activeSegmentCount == 0 {
				s.Infof("session:%v all segments finished...", s.key)
			}
		} else {
			s.Warnf("segment %d is inactive now,ignore it...", request.segmentId)
		}
		return nil
	}

	switch request.sequence {
	case 0:
		if s.segments[request.segmentId].sequence > 0 {
			s.Errorf("got an request missing sequence number, expected sequence number is %v",
				s.segments[request.segmentId].sequence+1)
			return errors.New("invalid request due to missing sequence number")
		}
	case 1:
		s.segments[request.segmentId].sequence = 1
	default:
		if s.segments[request.segmentId].sequence == request.sequence {
			s.Warnf("got a duplicate request, sequence number is %v", request.sequence)
		} else if s.segments[request.segmentId].sequence != request.sequence-1 {
			s.Errorf("got an out of order request, sequence number is %v, expected sequence number is %v",
				request.sequence, s.segments[request.segmentId].sequence+1)
			return errors.New("invalid request due to wrong sequence number")
		} else {
			s.segments[request.segmentId].sequence = request.sequence
		}
	}
	if !s.segments[request.segmentId].active {
		s.segments[request.segmentId].active = true
		s.activeSegmentCount++
	}
	return nil
}

func NewReadSession(key string) *ReadSession {
	return &ReadSession{
		BaseSession: BaseSession{key: key},
		metric:      flow.NewGpfdistMetric(),
	}
}

func NewWriteSession(key string) *WriteSession {
	return &WriteSession{BaseSession: BaseSession{key: key}, activeSegmentCount: -1}
}
