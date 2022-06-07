package event

import (
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/stretchr/testify/assert"
	"testing"
	"time"
)

type pesudoEventListener struct {
	id int
}

func newPesudoEventListener(id int) *pesudoEventListener {
	return &pesudoEventListener{id: id}
}

func (p *pesudoEventListener) Handle(event StatusEvent) {
	fmt.Printf("listener %v handle an event, message: %v\n", p.id, event.Message)
}

var t = &testing.T{}

func Example() {
	var got error
	// register listeners
	listener0 := newPesudoEventListener(0)
	got = RegisterStatusListener(listener0)
	assert.NoError(t, got)
	listener1 := newPesudoEventListener(1)
	got = RegisterStatusListener(listener1)
	assert.NoError(t, got)
	listener2 := newPesudoEventListener(2)
	got = RegisterStatusListener(listener2)
	assert.NoError(t, got)

	// new events
	event0 := StatusEvent{
		Message: "event zero",
	}
	got = EmitStatusEvent(event0)
	assert.Equal(t, errStatusEventLackOfJobID, got)
	event1 := StatusEvent{
		JobID:   "event1",
		Message: "event one",
	}
	event2 := StatusEvent{
		JobID:   "event2",
		Message: "event two",
	}

	// emit events
	got = EmitStatusEvent(event1)
	assert.NoError(t, got)
	got = EmitStatusEvent(event2)
	assert.NoError(t, got)
	eventBus.park()
	// Unordered output:
	// listener 0 handle an event, message: event one
	// listener 1 handle an event, message: event one
	// listener 2 handle an event, message: event one
	// listener 1 handle an event, message: event two
	// listener 0 handle an event, message: event two
	// listener 2 handle an event, message: event two
}

func TestIsSubmitted(t *testing.T) {
	e := StatusEvent{To: gpss.JobStatusSubmitted}
	got := e.IsSubmitted()
	assert.Equal(t, true, got)
}

func TestIsRemoved(t *testing.T) {
	e := StatusEvent{To: gpss.JobStatusRemoved}
	got := e.IsRemoved()
	assert.Equal(t, true, got)
}

func TestIsStarted(t *testing.T) {
	e := StatusEvent{To: gpss.JobStatusRunning}
	got := e.IsRunning()
	assert.Equal(t, true, got)
}

func TestIsStopped(t *testing.T) {
	e := StatusEvent{To: gpss.JobStatusStopped}
	got := e.IsStopped()
	assert.Equal(t, true, got)
}

func TestIsError(t *testing.T) {
	e := StatusEvent{To: gpss.JobStatusError}
	got := e.IsError()
	assert.Equal(t, true, got)
}

func TestIsSuccess(t *testing.T) {
	cases := []struct {
		from gpss.JobStatus
		to   gpss.JobStatus
		want bool
	}{
		{gpss.JobStatusRunning, gpss.JobStatusSuccess, true},
		{gpss.JobStatusError, gpss.JobStatusSuccess, false},
	}
	for _, c := range cases {
		e := StatusEvent{From: c.from, To: c.to}
		got := e.IsSuccess()
		assert.Equal(t, c.want, got)
	}
}

func TestIsStopRunning(t *testing.T) {
	cases := []struct {
		from gpss.JobStatus
		to   gpss.JobStatus
		want bool
	}{
		{gpss.JobStatusRunning, gpss.JobStatusError, true},
		{gpss.JobStatusRunning, gpss.JobStatusStopped, true},
		{gpss.JobStatusRunning, gpss.JobStatusUnspecified, false},
		{gpss.JobStatusSubmitted, gpss.JobStatusError, false},
		{gpss.JobStatusStopped, gpss.JobStatusStopped, false},
		{gpss.JobStatusRunning, gpss.JobStatusSuccess, true},
	}
	for _, c := range cases {
		e := StatusEvent{From: c.from, To: c.to}
		got := e.IsStopRunning()
		assert.Equal(t, c.want, got)
	}
}

func TestIsUpdated(t *testing.T) {
	cases := []struct {
		from gpss.JobStatus
		to   gpss.JobStatus
		want bool
	}{
		{gpss.JobStatusError, gpss.JobStatusSubmitted, true},
		{gpss.JobStatusSuccess, gpss.JobStatusSubmitted, true},
		{gpss.JobStatusStopped, gpss.JobStatusSubmitted, true},
		{gpss.JobStatusSubmitted, gpss.JobStatusSubmitted, true},
		{gpss.JobStatusRunning, gpss.JobStatusSubmitted, false},
	}
	for _, c := range cases {
		e := StatusEvent{From: c.from, To: c.to}
		got := e.IsUpdated()
		assert.Equal(t, c.want, got)
	}
}

func TestStatusChanged(t *testing.T) {
	e1 := StatusEvent{From: gpss.JobStatusSuccess, To: gpss.JobStatusSuccess}
	e2 := StatusEvent{From: gpss.JobStatusSubmitted, To: gpss.JobStatusRunning}
	assert.Equal(t, e1.StatusChanged(), false)
	assert.Equal(t, e2.StatusChanged(), true)
}

func TestAddListener(t *testing.T) {
	got := RegisterStatusListener(nil)
	assert.Equal(t, errListenerIsNil, got)
}

func TestInit(t *testing.T) {
	e := StatusEvent{
		From:    gpss.JobStatusUnspecified,
		To:      gpss.JobStatusSubmitted,
		Message: "a job is submitted",
		JobID:   "1001",
		JobName: "job_one",
	}
	assert.True(t, e.GetTime().Local().IsZero())
	err := e.init()
	assert.NoError(t, err)
	assert.False(t, e.GetTime().Local().IsZero())
}

func ExampleStatusEvent_Str() {
	backup := nowFunc
	defer func() {
		nowFunc = backup
	}()
	e := StatusEvent{
		JobID:   "foo_id",
		JobName: "foo_name",
		From:    gpss.JobStatusRunning,
		To:      gpss.JobStatusStopped,
		Message: "foo_message",
	}
	nowFunc = func() time.Time { return time.Date(2020, time.December, 13, 8, 0, 0, 0, time.UTC) }
	err := e.init()
	assert.NoError(t, err)
	fmt.Println(e.Str())
	// Output:
	// {JobName:foo_name JobID:foo_id From:JobStatusRunning To:JobStatusStopped Message:foo_message Time:20201213 08:00:00.00000}
}
