package controller

import (
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pkg/errors"
)

// errors
var (
	errJobNotFound = errors.New("job not found in job manager")
)

// JobDesc contains job running information
type JobDesc struct {
	jb       job.Job
	schedule *job.Schedule
	status   job.Status

	m                    sync.Mutex
	statusChangeListener []chan job.Status
	startTimes           int
}

// Lock locks the JobDesc
func (jd *JobDesc) Lock() {
	jd.m.Lock()
}

// Unlock unlocks the JobDesc
func (jd *JobDesc) Unlock() {
	jd.m.Unlock()
}

// SetRunning sets the job in running state, caller needs to hold the lock first.
func (jd *JobDesc) SetRunning() {
	jd.status.Code = job.JobRunning
	jd.status.ErrMsg = ""
	jd.status.ChangeTime = time.Now()
	jd.startTimes++
}

// Stop signals the job to stop and returns a chan for listening status change
func (jd *JobDesc) Stop(mode int) chan job.Status {
	jd.m.Lock()
	defer jd.m.Unlock()
	c := make(chan job.Status)
	if jd.status.Code != job.JobRunning {
		// Make a copy before unlock
		s := jd.status
		go func() {
			c <- s
			close(c)
		}()
		return c
	}

	jd.jb.Stop(mode)
	jd.statusChangeListener = append(jd.statusChangeListener, c)
	return c
}

// Wait waits for the job to stop, either successfully or due to error.
func (jd *JobDesc) Wait() job.Status {
	jd.m.Lock()
	if jd.status.Code != job.JobRunning {
		// Make a copy before unlock
		s := jd.status
		jd.m.Unlock()
		return s
	}
	c := make(chan job.Status)
	jd.statusChangeListener = append(jd.statusChangeListener, c)
	jd.m.Unlock()

	return <-c
}

// JobManager is responsible for storing and managing jobs, and their schedules.
type JobManager struct {
	jobs     map[string]*JobDesc
	rw       sync.RWMutex
	jobNames map[string]string //jobName to jobID map, jobName is alias of jobID
}

// NewJobManager creates a JobManager instance
func NewJobManager() *JobManager {
	return &JobManager{
		jobs:     make(map[string]*JobDesc),
		jobNames: make(map[string]string),
	}
}

// GetYaml returns the yaml content
func (jm *JobManager) GetYaml(jobID string) (yaml []byte, err error) {
	jobDesc, ok := jm.GetJobDescByID(jobID)
	if !ok {
		err = errJobNotFound
		return
	}
	info, err := jobDesc.jb.GetInfo()
	if nil != err {
		return
	}
	yaml = info.YamlContent
	return
}

// PutJob add job to manager if not exist. Otherwise do nothing.
// the caller should hold write lock of JobManager
func (jm *JobManager) PutJob(j job.Job, schedule *job.Schedule) bool {
	jobID := j.GetUniqueKey()
	jobName := j.GetName()
	if jobID == "" {
		return false
	}
	//get job by ID
	_, ok := jm.GetJobDescByID(jobID)
	if ok {
		return false
	}
	//get job by Name
	if jobName == "" {
		jobName = jobID
	}
	_, ok = jm.GetJobDescByName(jobName)
	if ok {
		return false
	}
	desc := &JobDesc{
		jb:       j,
		schedule: schedule,
		status: job.Status{
			Code: job.JobStopped,
		},
		statusChangeListener: nil,
		startTimes:           0,
	}

	jm.jobs[jobID] = desc
	jm.jobNames[jobName] = jobID
	emitEvent("PutJob", jobName, jobID, gpss.JobStatusUnspecified, gpss.JobStatusSubmitted)
	return true
}

// GetJobDescByID finds the JobDesc by id
func (jm *JobManager) GetJobDescByID(jobID string) (desc *JobDesc, ok bool) {
	if jobID != "" {
		desc, ok = jm.jobs[jobID]
	}
	return
}

// GetJobDescByName finds the JobDesc by name
func (jm *JobManager) GetJobDescByName(jobName string) (desc *JobDesc, ok bool) {
	if jobName != "" {
		var jobID string
		jobID, ok = jm.jobNames[jobName]
		if ok {
			desc, ok = jm.jobs[jobID]
		}
	}
	return
}

// DeleteJob deletes job for JobManager. Caller should hold write lock.
func (jm *JobManager) DeleteJob(j job.Job) {
	jobID := j.GetUniqueKey()
	if jobID == "" {
		return
	}
	jobName := j.GetName()
	if jobName != "" {
		delete(jm.jobNames, jobName)
	}
	delete(jm.jobs, jobID)
	// the from param is useless in this case
	emitEvent("DeleteJob", jobName, jobID, gpss.JobStatusUnspecified, gpss.JobStatusRemoved)
}

// retry schedules the job for retry
func (jm *JobManager) retry(interval time.Duration, retryJob job.Job, expectedStartTimes int) {
	time.Sleep(interval)
	// Need to lock JobManager here to block concurrent submit(replace) or delete request.
	// use RLock here to avoid hang issue, it should still block the submit/delete request
	jm.rw.RLock()
	defer jm.rw.RUnlock()
	jobID := retryJob.GetUniqueKey()
	jobName := retryJob.GetName()
	currentJobDesc, ok := jm.jobs[jobID]
	if !ok {
		gpss.Glogger.Warnf("Job %s doesn't exist anymore", jobName)
		return
	}
	currentJobDesc.m.Lock()
	defer currentJobDesc.m.Unlock()

	currentJob := currentJobDesc.jb
	if currentJob != retryJob {
		gpss.Glogger.Warnf("Job %s has been replaced, stop old schedule", jobName)
		return
	}

	if currentJobDesc.startTimes != expectedStartTimes {
		gpss.Glogger.Warnf("Job %s has been started during retry interval, stop schedule", jobName)
		return
	}

	// Pass no init options(quit-eof, force-reset) when retry.
	err := jm.RunJob(currentJobDesc, nil)
	if err != nil {
		gpss.Glogger.Errorf("Retry job %s failed, %v", jobName, err)
		return
	}
}

// RunJob tries to init the job first, and start it.
func (jm *JobManager) RunJob(desc *JobDesc, opts interface{}) (err error) {
	// Init job, clean resource if error
	err = desc.jb.Init(opts)
	if nil != err {
		jm.stopUnsafe(desc, err.Error())
		return
	}
	from := gpss.JobStatus(desc.status.Code)
	desc.SetRunning()
	emitEvent("RunJob", desc.jb.GetName(), desc.jb.GetUniqueKey(), from, gpss.JobStatusRunning)
	go desc.jb.Start(jm)
	return
}

// set and broadcast job status, caller should hold lock of JobDesc.
func (jm *JobManager) stopUnsafe(currentJobDesc *JobDesc, msg string) {
	currentJobDesc.status.ErrMsg = msg
	currentJobDesc.status.ChangeTime = time.Now()
	schedule := currentJobDesc.schedule
	jb := currentJobDesc.jb
	from := gpss.JobStatus(currentJobDesc.status.Code)
	if msg == "" {
		currentJobDesc.status.Code = job.JobStopped
		emitEvent("stopUnsafe", jb.GetName(), jb.GetUniqueKey(), from, gpss.JobStatusStopped)
	} else {
		currentJobDesc.status.Code = job.JobError
		emitEvent("stopUnsafe", jb.GetName(), jb.GetUniqueKey(), from, gpss.JobStatusError)
		if schedule.Retries != 0 {
			// Decrease retry count by one if it's positive.
			// -1 is unlimited.
			if schedule.Retries > 0 {
				gpss.Glogger.Infof("Job %s has %d times of retry", jb.GetName(), schedule.Retries)
				schedule.Retries--
			}
			gpss.Glogger.Infof("Schedule job %s to retry in %v", jb.GetName(), schedule.RetryInterval)
			go jm.retry(schedule.RetryInterval, jb, currentJobDesc.startTimes)
		}
	}
	gpss.Glogger.Debugf("JobManager.Broadcast: %v, %v", jb.GetUniqueKey(), len(currentJobDesc.statusChangeListener))

	// Broadcast status change to all listeners
	if len(currentJobDesc.statusChangeListener) > 0 {
		for _, c := range currentJobDesc.statusChangeListener {
			c <- currentJobDesc.status
			close(c)
		}
		currentJobDesc.statusChangeListener = nil
	}
}

// Stop should be called by job when it is finished or failed due to error
// Empty msg means job stopped successfully. Non empty msg means job error.
func (jm *JobManager) Stop(j job.Job, msg string) {
	jobID := j.GetUniqueKey()
	gpss.Glogger.Debugf("JobManager.Stop: %v", jobID)
	jm.rw.RLock()
	defer jm.rw.RUnlock()
	currentJobDesc, ok := jm.jobs[jobID]
	if !ok {
		return
	}
	currentJobDesc.m.Lock()
	defer currentJobDesc.m.Unlock()
	jm.stopUnsafe(currentJobDesc, msg)
}

func emitEvent(caller string, name, id string, from, to gpss.JobStatus) {
	e := event.StatusEvent{
		JobName: name,
		JobID:   id,
		From:    from,
		To:      to,
	}
	if err := event.EmitStatusEvent(e); nil != err {
		gpss.Glogger.Warnf("%v emit event: %v failed: %v", caller, e.Str(), err)
	}
}
