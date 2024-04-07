package listener

import (
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

// Notifier notifies when job's status changes.
type Notifier struct {
	forkers sync.Map
}

// NewNotifier creates a new Notifier.
func NewNotifier() (*Notifier, error) {
	return &Notifier{
		forkers: sync.Map{},
	}, nil
}

// Handle handles events
func (n *Notifier) Handle(e event.StatusEvent) {
	if err := n.handle(e); nil != err {
		gpss.Glogger.Warnf("job Notifier handle event failed, event: %v", e.Str())
	}
}

func (n *Notifier) handle(e event.StatusEvent) error {
	n.forkers.Range(func(key interface{}, value interface{}) bool {
		ch := key.(chan event.StatusEvent)
		go func() {
			select {
			case <-value.(chan struct{}):
				return
			case ch <- e:
			default:
				gpss.Glogger.Warnf("Job %s fails to send a status event. Job id is %v. Current status code is %v.", e.JobName, e.JobID, e.To)
			}
		}()
		return true
	})
	return nil
}

// Fork returns a listen channel
func (n *Notifier) Fork() chan event.StatusEvent {
	dataCh := make(chan event.StatusEvent, 256)
	stopCh := make(chan struct{})
	n.forkers.Store(dataCh, stopCh)
	return dataCh
}

// Unfork unregisters the channel
func (n *Notifier) Unfork(ch chan event.StatusEvent) {
	value, ok := n.forkers.LoadAndDelete(ch)
	if !ok {
		gpss.Glogger.Errorf("job Notifier Unfork failed, maybe cause some goroutine leak")
	} else {
		close(value.(chan struct{}))
	}
}
