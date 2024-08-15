package trigger

import "sync"

var (
	closedChannel chan struct{}
)

func init() {
	closedChannel = make(chan struct{})
	close(closedChannel)
}

// Trigger is a condition variable that's safe to wait in goroutines
type Trigger struct {
	status bool
	c      chan struct{}

	rw sync.RWMutex
}

// NewTrigger creates event variable
func NewTrigger(status bool) *Trigger {
	return &Trigger{
		status: status,
		c:      make(chan struct{}),
	}
}

// Set sets the event to true, and signals all listeners
func (e *Trigger) Set() bool {
	e.rw.Lock()
	defer e.rw.Unlock()
	if !e.status {
		e.status = true
		close(e.c)
		return true
	}

	return false
}

// Close release resources
func (e *Trigger) Close() {
	e.Set()
}

// Reset sets the event to false
func (e *Trigger) Reset() bool {
	e.rw.Lock()
	defer e.rw.Unlock()
	if e.status {
		e.status = false
		e.c = make(chan struct{})
		return true
	}
	return false
}

// Listen returns a channel that will be closed when triggered
func (e *Trigger) Listen() <-chan struct{} {
	e.rw.RLock()
	defer e.rw.RUnlock()
	if e.status {
		return closedChannel
	}
	return e.c
}

// Get returns the current status
func (e *Trigger) Get() bool {
	e.rw.RLock()
	defer e.rw.RUnlock()
	return e.status
}
