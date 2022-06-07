/*Package listener is the implementation of the listener interface in event.

Listeners are some kind of controllers, but only handle events.

Principles of listener:

1. listener should not rely on other packages except event package or interfaces/consts/variables in gpss root dir.

2. dependency should be interfaces and injected when NewXXXListener.

3. listener should handle events in the order of event emitted if needed.

4. listener should be tested independently.

*/
package listener

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

var collectorCtx = context.Background()

// JobCollectorListener records job's total number and running number
// by handling the job status event
// inc when add a job
// dec when remove a job
// incRunning when start a job
// decRunning when stop a job
// some methods are added to be used easily.
type JobCollectorListener struct {
	jc   gpss.JobCollectService
	tReq *gpss.JobCollectRequest // total request
	rReq *gpss.JobCollectRequest // running request
}

// NewJobCollectorListener returns a JobStatusEvent Listener to collect job info.
func NewJobCollectorListener(jc gpss.JobCollectService) (*JobCollectorListener, error) {
	return &JobCollectorListener{
		jc:   jc,
		tReq: gpss.NewJobCollectRequest(gpss.JobCollectTypeTotal),
		rReq: gpss.NewJobCollectRequest(gpss.JobCollectTypeRunning),
	}, nil
}

// Handle implements the event.StatusEventListener interface
func (c *JobCollectorListener) Handle(e event.StatusEvent) {
	if err := c.handle(e); nil != err {
		gpss.Glogger.Warnf("job collector handle event failed, event: %v", e.Str())
	}
}

func (c *JobCollectorListener) handle(e event.StatusEvent) (err error) {
	if !e.StatusChanged() {
		return
	}
	switch {
	case e.IsSubmitted():
		err = c.inc()
	case e.IsRemoved():
		err = c.dec()
	case e.IsRunning():
		err = c.incRunning()
	case e.IsStopRunning():
		err = c.decRunning()
	}
	return
}

func (c *JobCollectorListener) inc() error {
	return c.jc.Inc(collectorCtx, c.tReq)
}

func (c *JobCollectorListener) dec() error {
	return c.jc.Dec(collectorCtx, c.tReq)
}

func (c *JobCollectorListener) incRunning() error {
	return c.jc.Inc(collectorCtx, c.rReq)
}

func (c *JobCollectorListener) decRunning() error {
	return c.jc.Dec(collectorCtx, c.rReq)
}
