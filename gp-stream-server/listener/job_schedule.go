package listener

import (
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

// retry info channel
var RetryChannel = make(chan string)

type JobScheduleListener struct {
	mu sync.Mutex
}

// NewScheduleListener returns a JobStatusEvent Listener to collect job info.
func NewJobScheduleListener() (*JobScheduleListener, error) {
	return &JobScheduleListener{
		mu: sync.Mutex{},
	}, nil
}

// Handle implements the event.StatusEventListener interface
func (c *JobScheduleListener) Handle(e event.StatusEvent) {
	if err := c.handle(e); nil != err {
		gpss.Glogger.Warnf("job retry collector handle event failed, event: %v", e.Str())
	}
}

func (c *JobScheduleListener) handle(e event.StatusEvent) error {
	var err error
	if e.IsError() && retryCheck(e) {
		go func() {
			gpss.Glogger.Infof("Job Retry Listerner, %s", e.JobRetryInfo)
			time.Sleep(e.JobRetryInfo.RetryInterval)
			e.JobRetryInfo.Times++
			RetryChannel <- e.JobID
		}()
	}
	if e.Message == "replace old job" {
		gpss.Glogger.Warnf("retry job %s has been replaced, stop old schedule", e.JobName)
	}
	return err
}

// if need to retry
// does job exist?
// does retry times remain?
// func retryCheck(id string, name string, retryInfo *event.RetryInfo) bool {
func retryCheck(e event.StatusEvent) bool {
	var name = e.JobName
	var retryInfo = e.JobRetryInfo
	if !retryInfo.IsRetryOn() {
		gpss.Glogger.Warnf("retry job %s is disabled, stop schedule", name)
		return false
	}
	if retryInfo.IsRetryLimitReached() {
		gpss.Glogger.Warnf("retry job %s times reach limit, stop schedule", name)
		return false
	}
	if remain := retryInfo.GetRemainRetryTimes(); remain > 0 {
		gpss.Glogger.Infof("Job %s has %d times of retry", name, remain)
	}
	gpss.Glogger.Infof("Schedule job %s to retry in %v", name, e.JobRetryInfo.RetryInterval)
	return true
}
