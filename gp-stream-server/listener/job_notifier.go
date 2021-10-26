package listener

import (
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

// Notifier notifies when job's status changes.
type Notifier struct {
	mu      sync.Mutex
	forkers sync.Map
}

// NewNotifier creates a new Notifier.
func NewNotifier() (*Notifier, error) {
	return &Notifier{
		mu:      sync.Mutex{},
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
			ch <- e
		}()
		return true
	})
	return nil
}

// Fork returns a listen channel
func (n *Notifier) Fork() <-chan event.StatusEvent {
	ch := make(chan event.StatusEvent)
	n.forkers.Store(ch, true)
	return ch
}

// Unfork unregisters the channel
func (n *Notifier) Unfork(ch <-chan event.StatusEvent) {
	n.forkers.Delete(ch)
}
