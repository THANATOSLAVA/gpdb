package listener

import (
	"context"
	"os/exec"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
)

// retry info channel
var RetryChannel = make(chan string)

var ScheduleChannel = make(chan ScheduleItem, 4096)
var TimeupChannel = make(chan ScheduleItem, 4096)
var pq = *NewSchedulePQ()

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
	if e.IsError() && retryCheck(e.JobName, e.JobRetryInfo) {
		go func() {
			gpss.Glogger.Infof("Job Schedule Listerner: retry, %s", e.JobRetryInfo)
			time.Sleep(e.JobRetryInfo.RetryInterval)
			e.JobRetryInfo.Times++
			RetryChannel <- e.JobID
		}()
	}
	if e.Message == event.MsgReplace {
		gpss.Glogger.Warnf("retry job %s has been replaced, stop old schedule", e.JobName)
	} else if e.Message == event.MsgScheduleStop {
		gpss.Glogger.Debugf("ScheduleListener receives a job schedule stop plan, JobName: %s", e.JobName)
		newItem := ScheduleItem{
			JobID:    e.JobID,
			Action:   "stop",
			planTime: time.Now().Add(e.JobTimerInfo.RunningDuration),
		}
		ScheduleChannel <- newItem
	} else if e.Message == event.MsgScheduleRestart {
		gpss.Glogger.Debugf("ScheduleListener receives a job schedule restart plan, JobName: %s", e.JobName)
		if restartCheck(e.JobName, e.JobTimerInfo) {
			newItem := ScheduleItem{
				JobID:    e.JobID,
				Action:   "start",
				planTime: time.Now().Add(e.JobTimerInfo.AutoStopRestartInterval),
			}
			ScheduleChannel <- newItem
			e.JobTimerInfo.Times++
			gpss.Glogger.Debugf("JobName %s has retried %d times, remaining %d times", e.JobName, e.JobTimerInfo.Times, e.JobTimerInfo.MaxRestartTimes-e.JobTimerInfo.Times)
		}
	}
	err1 := alert(e)
	if nil != err1 {
		return err1
	}
	return err
}

func alert(e event.StatusEvent) error {
	var err error
	if (e.To == gpss.JobStatusStopped || e.To == gpss.JobStatusError) && e.JobAlert != nil {
		if e.JobAlert.Command != "" {
			var ctx context.Context
			if e.JobAlert.Timeout == time.Duration(0) {
				ctx = context.Background()
			} else {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(context.Background(), e.JobAlert.Timeout)
				defer cancel()
			}
			cmd := exec.CommandContext(ctx, e.JobAlert.Command)
			if e.JobAlert.Workdir != "" {
				cmd.Dir = e.JobAlert.Workdir
			}
			envJobName := "GPSSJOB_NAME=" + e.JobName
			envJobStatus := "GPSSJOB_STATUS=" + e.To.String()
			envJobDetail := "GPSSJOB_DETAIL=" + e.Message
			cmd.Env = []string{envJobName, envJobStatus, envJobDetail}
			err = cmd.Run()
			if err != nil {
				gpss.Glogger.Infof("the Running of alter program error, %v", err)
				return err
			}
		}
	}
	return err
}

// if need to retry
// does job exist?
// does retry times remain?
func retryCheck(name string, retryInfo *event.RetryInfo) bool {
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
	gpss.Glogger.Infof("Schedule job %s to retry in %v", name, retryInfo.RetryInterval)
	return true
}

// if need to restart
// is job running?
// does restart times remain?
func restartCheck(name string, timerInfo *event.TimerInfo) bool {
	if timerInfo.IsRestartLimitReached() {
		gpss.Glogger.Warnf("restart job %s times reach limit, stop schedule", name)
		return false
	}
	return true
}

func (c *JobScheduleListener) Prepare() {
	go func() {
		for {
			var effective time.Time
			now := time.Now().Local()
			if !pq.IsEmpty() {
				effective = pq.GetTop().planTime
			} else {
				effective = now.AddDate(100, 0, 0)
			}
			select {
			case newItem := <-ScheduleChannel: // register a job
				gpss.Glogger.Debugf("A job is registered in ScheduleChannel")
				pq.removeIDfromPQ(newItem.JobID)
				if newItem.Action == "stop" {
					pq.Enqueue(&newItem)
					gpss.Glogger.Infof("Schedule: JobID %s will stop at %v", newItem.JobID, newItem.planTime)
				} else if newItem.Action == "start" {
					pq.Enqueue(&newItem)
					gpss.Glogger.Infof("Schedule: JobID %s will restart at %v", newItem.JobID, newItem.planTime)
				}
			case <-time.After(effective.Sub(now)): // time is up
				if !pq.IsEmpty() {
					TimeupChannel <- *pq.GetTop()
					_, ok := pq.Dequeue()
					if ok {
						gpss.Glogger.Debugf("Schedule: remove a item from PriorityQueue.\n")
					}
				}
			}
		}
	}()
}
