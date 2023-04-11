/*
Package event is an package of event-listener pattern implementation.

The package provides interfaces and functions for gpss job status change.
StatusEventListener interface, any implementations should call RegisterStatusListener() to register itself.
Call EmitStatusEvent() to emit an status event.
*/
package event

import (
	"errors"
	"fmt"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
)

// errors
var (
	errStatusEventLackOfJobID = errors.New("status event lack of job ID")
	errListenerIsNil          = errors.New("listener is nil")
)

// emitEvent Message
const (
	MsgReplace         = "replace old job"
	MsgScheduleStop    = "schedule plan to stop"
	MsgScheduleRestart = "schedule plan to restart"
)

var nowFunc = func() time.Time {
	return time.Now()
}

type EmitEventInfo struct {
	Caller    string
	Name      string
	Id        string
	From      gpss.JobStatus
	To        gpss.JobStatus
	Msg       string
	JobYaml   []byte
	Summary   gpss.JobExecSummary
	RetryInfo *RetryInfo
	TimerInfo *TimerInfo
	Alert     *Alert
}

// StatusEvent is an event bus of job status change, including:
// JobInfo and optional message.
type StatusEvent struct {
	JobName           string         // job info: name
	JobID             string         // job info: id
	JobYaml           []byte         // job yaml
	From              gpss.JobStatus // before job status
	To                gpss.JobStatus // current job status, redundancy with jobInfo,use status easily
	Message           string         // extra messages, optional
	Time              myTime         // created time, auto set
	TotalAffectedRows int64          // total affected rows
	TotalRejectedRows int64          // total rejected rows
	JobRetryInfo      *RetryInfo     // retry information
	JobTimerInfo      *TimerInfo     // timer information
	JobAlert          *Alert         // alert information
}

// init checks and sets some values.
func (e *StatusEvent) init() error {
	if err := e.checkJobID(); nil != err {
		return err
	}
	e.Time = myTime(nowFunc())
	return nil
}

// Str describes event as human readable string
func (e StatusEvent) Str() string {
	s := fmt.Sprintf("JobName:%v JobID:%v ", e.JobName, e.JobID)
	s = s + fmt.Sprintf("From:%v To:%v ", e.From, e.To)
	s = s + fmt.Sprintf("Message:%v Time:%v", e.Message, e.Time)
	return s
}

func (e StatusEvent) checkJobID() error {
	if "" == e.JobID {
		return errStatusEventLackOfJobID
	}
	return nil
}

// GetTime returns event created time.
func (e StatusEvent) GetTime() time.Time {
	return time.Time(e.Time)
}

// IsSucess returns if job status has finished successfully.
func (e StatusEvent) IsSuccess() bool {
	return e.From == gpss.JobStatusRunning && e.To == gpss.JobStatusSuccess
}

// IsSubmitted returns if job status is submitted status.
func (e StatusEvent) IsSubmitted() bool {
	// only from unspecified to submitted is realy Submit a new job
	return e.From == gpss.JobStatusUnspecified && e.To == gpss.JobStatusSubmitted
}

// IsUpdated returns if job's config is replaced.
func (e StatusEvent) IsUpdated() bool {
	// job maybe replaced, status: error/stopped/success/submitted -> submitted
	return e.From != gpss.JobStatusRunning && e.To == gpss.JobStatusSubmitted
}

// IsRemoved returns if a job is removed.
// the StatusEvent.from is not needed.
func (e StatusEvent) IsRemoved() bool {
	return e.To == gpss.JobStatusRemoved
}

// IsRunning returns if a job is started.
// TODO: use From to judge status when all listeners are implemented.
func (e StatusEvent) IsRunning() bool {
	return e.To == gpss.JobStatusRunning
}

// IsStopped returns if a job is stopped.
func (e StatusEvent) IsStopped() bool {
	return e.To == gpss.JobStatusStopped
}

// IsStopRunning is different from IsStopped.
// It represents a job's status is changed from running to
// others(stopped, error).
func (e StatusEvent) IsStopRunning() bool {
	fromRunning := (e.From == gpss.JobStatusRunning)
	toErrOrStop := (e.To == gpss.JobStatusStopped || e.To == gpss.JobStatusError || e.To == gpss.JobStatusSuccess)
	return fromRunning && toErrOrStop
}

// IsError returns if a job is error.
func (e StatusEvent) IsError() bool {
	return e.To == gpss.JobStatusError
}

// StatusChanged returns if the job status is changed
func (e *StatusEvent) StatusChanged() bool {
	return e.From != e.To
}

// StatusEventListener  is a listener for StatusEvent.
// When an event is emitted, it will call each listener's Handle method
// The event is not responsible for Handle, it only tell listeners that an event is emitted.
// So, each listener implementation should handle all things in it's Handle method including error handling
// and should not block which means that
// the Handle method should return as early as possible once it handled the event.
// The listener must not change the event, even temporarily!.
type StatusEventListener interface {
	Handle(event StatusEvent)
}

// RegisterStatusListener registers a status event listener
// The function is not concurrency-safe and it doesn't need to be.
// Register listeners before program can handle requests.
func RegisterStatusListener(listener StatusEventListener) error {
	return eventBus.addListener(listener)
}

// EmitStatusEvent emits an job status event, notify the listeners.
// The function returns when all the listeners's handler functions return.
// StatusEventBus guarantees that the event is emitted one by one but
// listeners is unordered in each emit.
// If the event is invalid, an error is returned.
func EmitStatusEvent(event StatusEvent) error {
	e := &event
	if err := e.init(); err != nil {
		return err
	}
	eventBus.emit(*e)
	return nil
}

var eventBus *statusEventBus

// StatusEventBus is a bus of StatusEvent.
type statusEventBus struct {
	listeners []StatusEventListener
	requestCh chan StatusEvent
	wg        sync.WaitGroup
	stop      chan struct{} // internal use only for testing.
}

// newStatusEventBus returns an statusEventBus.
func newStatusEventBus() *statusEventBus {
	return &statusEventBus{
		listeners: make([]StatusEventListener, 0),
		requestCh: make(chan StatusEvent),
		wg:        sync.WaitGroup{},
		stop:      make(chan struct{}),
	}
}

// event order is guaranteed
// event is broadcasted to listeners when all previous event's handle functions are done.
func (bus *statusEventBus) emit(event StatusEvent) {
	bus.requestCh <- event
}

// run the bus
func (bus *statusEventBus) run() {
	go func() {
		for event := range bus.requestCh {
			bus.wg.Add(len(bus.listeners))
			for _, l := range bus.listeners {
				listener := l
				go func() {
					defer bus.wg.Done()
					listener.Handle(event)
				}()
			}
			bus.wg.Wait()
		}
		bus.stop <- struct{}{}
	}()
}

// park the bus, block until all events are handled.
// internal use only.
func (bus *statusEventBus) park() {
	close(bus.requestCh)
	<-bus.stop
}

// addListener adds a listener to StatusEvent
func (bus *statusEventBus) addListener(listener StatusEventListener) error {
	if nil == listener {
		return errListenerIsNil
	}
	bus.listeners = append(bus.listeners, listener)
	return nil
}

type myTime time.Time

func (mt myTime) String() string {
	return time.Time(mt).Format(gpss.DateTimeStampFormat)
}

func init() {
	eventBus = newStatusEventBus()
	eventBus.run()
}
