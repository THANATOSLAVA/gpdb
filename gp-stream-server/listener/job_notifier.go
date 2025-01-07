package listener

import (
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

const maxFailingTimes = 5

// Notifier notifies when job's status changes.
type Notifier struct {
	forkers sync.Map
}
type channelInfo struct {
	stopCh       chan struct{}
	mu           sync.Mutex
	failingCount int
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
		chInfo := value.(*channelInfo)
		stopCh := chInfo.stopCh
		chInfo.mu.Lock()
		defer chInfo.mu.Unlock()
		select {
		case <-stopCh:
			return true
		case ch <- e:
		default:
			chInfo.failingCount++
			if chInfo.failingCount >= maxFailingTimes {
				gpss.Glogger.Warnf("Job %s failed to send a status event for %d times, Max Failing times reached, will close the channel", e.JobName, chInfo.failingCount)
				chInfo.failingCount = 0
				n.Unfork(ch)
				close(ch)
			} else {
				gpss.Glogger.Warnf("Job %s failed to send a status event for %d time(s).", e.JobName, chInfo.failingCount)
			}
		}
		return true
	})
	return nil
}

// Fork returns a listen channel
func (n *Notifier) Fork() chan event.StatusEvent {
	dataCh := make(chan event.StatusEvent, 256)
	stopCh := make(chan struct{})
	chInfo := &channelInfo{
		stopCh:       stopCh,
		failingCount: 0,
	}

	n.forkers.Store(dataCh, chInfo)
	return dataCh
}

// Unfork unregisters the channel
func (n *Notifier) Unfork(ch chan event.StatusEvent) {
	value, ok := n.forkers.LoadAndDelete(ch)
	if !ok {
		gpss.Glogger.Infof("job Notifier has already been unforked")
	} else {
		gpss.Glogger.Infof("job Notifier Unfork successfully")
		close((value.(*channelInfo)).stopCh)
	}
}
