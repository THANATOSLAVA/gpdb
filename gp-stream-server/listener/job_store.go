package listener

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

var jobStoreCtx = context.Background()

// JobStoreListener handles the events to update job store.
type JobStoreListener struct {
	jyp gpss.JobYamlProvider // temporary used.
	js  gpss.JobStoreService
}

// NewJobStoreListener returns a JobStatusEvent Listener to update job store.
func NewJobStoreListener(jyp gpss.JobYamlProvider, js gpss.JobStoreService) (controller *JobStoreListener, err error) {
	return &JobStoreListener{
		jyp: jyp,
		js:  js,
	}, nil
}

// Handle implements the event.StatusEventListener interface
func (l *JobStoreListener) Handle(e event.StatusEvent) {
	if err := l.handle(e); nil != err {
		gpss.Glogger.Warnf("job store listener handles event failed, event: %v", e.Str())
	}
}

func (l *JobStoreListener) handle(e event.StatusEvent) error {
	var err error
	switch {
	case e.IsSubmitted():
		// add to job store
		err = l.addJob(e)
	case e.IsRemoved():
		// remove from job store
		err = l.removeJob(e)
	case e.IsStopped(), e.IsRunning(), e.IsError():
		// update job store
		err = l.updateJob(e)
	}
	return err
}

func (l *JobStoreListener) addJob(e event.StatusEvent) (err error) {
	// get yaml content
	id := e.JobID
	yamlContent, err := l.jyp.GetYaml(id)
	if nil != err {
		return
	}
	req := &gpss.JobStoreAddRequest{
		ID:         id,
		Name:       e.JobName,
		YmlContent: yamlContent,
	}
	err = l.js.Add(jobStoreCtx, req)
	return
}

func (l *JobStoreListener) removeJob(e event.StatusEvent) (err error) {
	req := &gpss.JobStoreRemoveRequest{
		IDs: []string{e.JobID},
	}
	_, err = l.js.Remove(jobStoreCtx, req)
	return
}

func (l *JobStoreListener) updateJob(e event.StatusEvent) (err error) {
	req := &gpss.JobStoreSetStatusRequest{
		ID:   e.JobID,
		Code: int(e.To),
	}
	err = l.js.SetStatus(jobStoreCtx, req)
	return
}
