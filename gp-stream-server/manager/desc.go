package manager

import (
	"errors"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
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
	s         *StatusDesc // status related
	retryInfo *retryInfo  // retry related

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
	return desc, nil
}

func (d *jobDesc) initRetry(info gpss.JobInfo) {
	max, interval := info.MaxRetries, info.RetryInterval
	d.retryInfo = &retryInfo{
		MaxRetries:    max,
		RetryInterval: interval,
	}
	if max != 0 {
		d.retryInfo.exist = true
		d.retryInfo.enable = true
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
	d.s.set(s, msg)
}

func (d *jobDesc) setStatusSubmitted() {
	d.s.set(gpss.JobStatusSubmitted, statusMsgSubmitted)
}

func (d *jobDesc) setStatusRunning() {
	d.s.set(gpss.JobStatusRunning, statusMsgRunning)
}

func (d *jobDesc) setStatusStopped() {
	d.s.set(gpss.JobStatusStopped, statusMsgStopped)
}

func (d *jobDesc) setStatusSuccess() {
	d.s.set(gpss.JobStatusSuccess, statusMsgSuccess)
}

func (d *jobDesc) setStatusError(msg string) {
	d.s.set(gpss.JobStatusError, msg)
}

func (d *jobDesc) getTimes() int {
	return d.retryInfo.times
}

// disable job retry if stopped by user
func (d *jobDesc) disableRetry() {
	if !d.retryInfo.exist {
		return
	}
	d.retryInfo.enable = false
}

// enable job retry if started by user
func (d *jobDesc) enableRetry() {
	if !d.retryInfo.exist {
		return
	}
	d.retryInfo.enable = true
}

// if job retry is enabled or not
func (d *jobDesc) isRetryOn() bool {
	if !d.retryInfo.exist {
		return false
	}
	return d.retryInfo.enable
}

func (d *jobDesc) getRetryInterval() (interval time.Duration, ok bool) {
	if !d.isRetryOn() {
		return
	}
	interval, ok = d.retryInfo.RetryInterval, true
	return
}

// reset should be called when job start running again.
func (d *jobDesc) reset() {
	d.readyForCancel = make(chan struct{})
	if !d.retryInfo.exist {
		return
	}
	d.retryInfo.times = 0
}

func (d *jobDesc) cancel() {
	<-d.readyForCancel
	d.cancelFunc()
}

// is retry times limit reached?
func (d *jobDesc) isRetryLimitReached() bool {
	limit := d.retryInfo.MaxRetries
	if limit < 0 {
		return false
	}
	times := d.retryInfo.times
	return times >= limit
}

// -1 means forever
func (d *jobDesc) getRemainRetryTimes() int {
	limit := d.retryInfo.MaxRetries
	if limit < 0 {
		return -1
	}
	return limit - d.getTimes()
}

func (d *jobDesc) addRetryTime() {
	d.retryInfo.times++
}

// interval used for easily constructs response.
func (d *jobDesc) toListResponse() ListResponse {
	return ListResponse{
		job: d.job,
		sd:  *d.s,
	}
}

// retryInfo contains all info about job retry.
type retryInfo struct {
	exist         bool          // has retry or not
	enable        bool          // need to turn retry off if needed
	times         int           // times that has been already tried, clear if job begins to run
	MaxRetries    int           // same as JobInfo.MaxRetries, for easily used
	RetryInterval time.Duration // same as JobInfo.RetryInterval, for easily used
}

// StatusDesc is super set of gpss.JobStatus.
// It describes the job status' change time and related messages.
type StatusDesc struct {
	Status    gpss.JobStatus // use gpss.JobStatus instead of job.Status
	UpdatedAt time.Time      // the timestamp status changed
	Msg       string         // the message status changed
}

func newStatusDesc() *StatusDesc {
	return &StatusDesc{
		Status: gpss.JobStatusUnspecified,
	}
}

// job status msg
const (
	statusMsgSubmitted = "job is submitted"
	statusMsgRunning   = "job is running"
	statusMsgStopped   = "job is stopped"
	statusMsgSuccess   = "job finished successfully"
)

func (s *StatusDesc) set(status gpss.JobStatus, msg string) {
	s.Status = status
	s.Msg = msg
	s.UpdatedAt = time.Now()
}
