package manager

import (
	"errors"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	event "github.com/pivotal/gp-stream-server/event"
)

var (
	errEmptyJobID   = errors.New("empty job id")
	errEmptyJobName = errors.New("empty job name")
)

// jobDesc is a super set of job interface.
// It describes the job's information beyond the job interface.
type jobDesc struct {
	job       gpss.Job
	cond      *sync.Cond
	s         *gpss.StatusDesc // status related
	retryInfo *event.RetryInfo // retry related
	timerInfo *event.TimerInfo // timer related
	alert     *event.Alert     // alert related
	// readyForCancel is used to sync cancelFunc function.
	// An cancelFunc should be pushed into readyForCancel.
	// before a job is doing real work.
	// It's used to cancel the job.
	readyForCancel chan struct{}
	cancelFunc     func()
}

// check JobInfo
func verifyInfo(info gpss.JobInfo) error {
	switch {
	case "" == info.ID:
		return errEmptyJobID
	case "" == info.Name:
		return errEmptyJobName
	default:
		return nil
	}
}

// newJobDesc returns a jobDesc of job.
// jobID can't be empty.
// jobName will be set to jobID if empty.
func newJobDesc(job gpss.Job, mu *sync.Mutex) (desc *jobDesc, err error) {
	info := job.GetInfo()
	if err = verifyInfo(info); nil != err {
		return nil, err
	}
	desc = &jobDesc{
		job: job,
		s:   newStatusDesc(),
	}
	desc.cond = sync.NewCond(mu)
	desc.readyForCancel = make(chan struct{})
	desc.initRetry(info)
	desc.initTimer(info)
	desc.initAlert(info)
	return desc, nil
}

func (d *jobDesc) initRetry(info gpss.JobInfo) {
	max, interval := info.MaxRetries, info.RetryInterval
	d.retryInfo = &event.RetryInfo{
		MaxRetries:    max,
		RetryInterval: interval,
	}
	if max != 0 {
		d.retryInfo.Exist = true
		d.retryInfo.Enable = true
	}
}

func (d *jobDesc) initTimer(info gpss.JobInfo) {
	runningDuration, autoStopRestartInterval := info.RunningDuration, info.AutoStopRestartInterval
	maxRestartTimes, quitAtEOFAfter := info.MaxRestartTimes, info.QuitAtEOFAfter
	d.timerInfo = &event.TimerInfo{
		RunningDuration:         runningDuration,
		AutoStopRestartInterval: autoStopRestartInterval,
		MaxRestartTimes:         maxRestartTimes,
		QuitAtEOFAfter:          quitAtEOFAfter,
		Times:                   0,
		AutoStopFlag:            false,
	}
}

func (d *jobDesc) initAlert(info gpss.JobInfo) {
	command, workdir, timeout := info.Command, info.Workdir, info.Timeout
	d.alert = &event.Alert{
		Command: command,
		Workdir: workdir,
		Timeout: timeout,
	}
}

func (d *jobDesc) isRunning() bool {
	return d.s.Status == gpss.JobStatusRunning
}

func (d *jobDesc) isStopped() bool {
	return d.s.Status == gpss.JobStatusStopped
}

func (d *jobDesc) getInfo() gpss.JobInfo {
	return d.job.GetInfo()
}

func (d *jobDesc) getName() string {
	return d.getInfo().Name
}

func (d *jobDesc) getID() string {
	return d.getInfo().ID
}

func (d *jobDesc) getYaml() []byte {
	return d.getInfo().Yaml
}

func (d *jobDesc) getExecSummary() gpss.JobExecSummary {
	return d.job.GetJobExecSummary()
}

func (d *jobDesc) getStatus() gpss.JobStatus {
	return d.s.Status
}

func (d *jobDesc) setStatus(s gpss.JobStatus, msg string) {
	d.s.Set(s, msg)
}

func (d *jobDesc) setStatusSubmitted() {
	d.s.Set(gpss.JobStatusSubmitted, gpss.StatusMsgSubmitted)
}

func (d *jobDesc) setStatusRunning() {
	d.s.Set(gpss.JobStatusRunning, gpss.StatusMsgRunning)
}

func (d *jobDesc) setStatusStopped() {
	d.s.Set(gpss.JobStatusStopped, gpss.StatusMsgStopped)
}

func (d *jobDesc) setStatusSuccess() {
	d.s.Set(gpss.JobStatusSuccess, gpss.StatusMsgSuccess)
}

func (d *jobDesc) setStatusError(msg string) {
	d.s.Set(gpss.JobStatusError, msg)
}

// disable job retry if stopped by user
func (d *jobDesc) disableRetry() {
	if !d.retryInfo.Exist {
		return
	}
	d.retryInfo.Enable = false
}

// reset used retry times to 0
func (d *jobDesc) reset() {
	if !d.retryInfo.Exist {
		return
	}
	d.retryInfo.Times = 0
}

func (d *jobDesc) cancel() {
	<-d.readyForCancel
	d.cancelFunc()
}

// interval used for easily constructs response.
func (d *jobDesc) toListResponse() gpss.ListResponse {
	return gpss.ListResponse{
		Job: d.job,
		SD:  *d.s,
	}
}

func newStatusDesc() *gpss.StatusDesc {
	return &gpss.StatusDesc{
		Status: gpss.JobStatusUnspecified,
	}
}
