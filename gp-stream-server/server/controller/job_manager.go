package controller

import (
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/server/job"
)

type JobDesc struct {
	jb       job.Job
	schedule *job.Schedule
	status   job.Status

	m sync.Mutex
}

func (jd *JobDesc) GetStatus() job.Status {
	jd.m.Lock()
	defer jd.m.Unlock()
	// returns a copy
	return jd.status
}

func (jd *JobDesc) SetRunning() {
	jd.m.Lock()
	jd.status.Code = job.JobRunning
	jd.status.ErrMsg = ""
	jd.status.ChangeTime = time.Now()
	jd.m.Unlock()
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

// Guard is used to protect concourrent access.
// Call Lock() for write access. RLock() for readonly access.
func (jm *JobManager) Guard() *sync.RWMutex {
	return &jm.rw
}

// PutJob add job to manager if not exist. Otherwise do nothing.
// FIXME: need to add lock here? In gpkafka_server, already using Guard() to lock the JobManager,
// so I think there is no need to lock here.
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
	}
	jm.jobs[jobID] = desc
	jm.jobNames[jobName] = jobID
	return true
}

func (jm *JobManager) GetJobDescByID(jobID string) (desc *JobDesc, ok bool) {
	if jobID != "" {
		desc, ok = jm.jobs[jobID]
	}
	return
}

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
}

// retry schedules the job for retry
func (jm *JobManager) retry(interval time.Duration, retryJob job.Job) {
	time.Sleep(interval)
	// Need to lock JobManager here to block concurrent submit(replace) or delete request.
	jm.rw.Lock()
	defer jm.rw.Unlock()
	jobID := retryJob.GetUniqueKey()
	jobName := retryJob.GetName()
	currentJobDesc, ok := jm.jobs[jobID]
	if !ok {
		gplog.Warn("Job %s doesn't exist anymore", jobName)
		return
	}

	currentJob := currentJobDesc.jb
	if currentJob != retryJob {
		gplog.Warn("Job %s has been replaced, stop old schedule", jobName)
		return
	}
	// Pass no init options(quit-eof, force-reset) when retry.
	err := currentJob.Init(nil)
	if err != nil {
		gplog.Error("Retry job %s failed, %v", jobName, err)
		// Setup next round of retry.
		jm.Stop(currentJob, err.Error())
		return
	}
	currentJobDesc.SetRunning()
	go currentJob.Start(jm)
}

// Stop should be called by job when it is finished or failed due to error
// Empty msg means job stopped successfully. Non empty msg means job error.
func (jm *JobManager) Stop(j job.Job, msg string) {
	jobID := j.GetUniqueKey()
	currentJobDesc, ok := jm.jobs[jobID]
	if !ok {
		return
	}
	currentJobDesc.m.Lock()
	defer currentJobDesc.m.Unlock()
	currentJobDesc.status.ErrMsg = msg
	currentJobDesc.status.ChangeTime = time.Now()
	schedule := currentJobDesc.schedule
	if msg == "" {
		currentJobDesc.status.Code = job.JobStopped
	} else {
		currentJobDesc.status.Code = job.JobError
		if schedule.Retries != 0 {
			// Decrease retry count by one if it's positive.
			// -1 is unlimited.
			if schedule.Retries > 0 {
				gplog.Info("Job %s has %d times of retry", j.GetName(), schedule.Retries)
				schedule.Retries--
			}
			gplog.Info("Schedule job %s to retry in %v", j.GetName(), schedule.RetryInterval)
			go jm.retry(schedule.RetryInterval, j)
		}
	}
}
