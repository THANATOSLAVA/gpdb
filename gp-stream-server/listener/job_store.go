package listener

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

var jobStoreCtx = context.Background()

// JobStoreListener handles the events to update job store.
type JobStoreListener struct {
	js gpss.JobStoreService
}

// NewJobStoreListener returns a JobStatusEvent Listener to update job store.
func NewJobStoreListener(js gpss.JobStoreService) (controller *JobStoreListener, err error) {
	return &JobStoreListener{
		js: js,
	}, nil
}

// Handle implements the event.StatusEventListener interface
func (l *JobStoreListener) Handle(e event.StatusEvent) {
	if err := l.HandleWithError(e); nil != err {
		gpss.Glogger.Warnf("job store listener handles event failed, event: %v", e.Str())
	}
}

func (l *JobStoreListener) HandleWithError(e event.StatusEvent) (err error) {
	if !e.StatusChanged() {
		return
	}
	switch {
	case e.IsSubmitted(), e.IsUpdated():
		// add to job store
		err = l.addJob(e)
	case e.IsRemoved():
		// remove from job store
		err = l.removeJob(e)
	default:
		// update job store
		err = l.updateJob(e)
	}
	return
}

func (l *JobStoreListener) addJob(e event.StatusEvent) (err error) {
	req := &gpss.JobStoreAddRequest{
		ID:         e.JobID,
		Name:       e.JobName,
		YmlContent: e.JobYaml,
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
