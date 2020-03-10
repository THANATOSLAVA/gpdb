package controller

import (
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/server/job"
)

// JobManager is responsible for storing and managing jobs, and their schedules.
type JobManager struct {
	jobs      map[string]job.Job
	schedules map[string]*job.Schedule
	rw        sync.RWMutex
	//get jobId and get job status
	uniqueJobs sync.Map
}

// NewJobManager creates a JobManager instance
func NewJobManager() *JobManager {
	return &JobManager{
		jobs:      make(map[string]job.Job),
		schedules: make(map[string]*job.Schedule),
	}
}

// Guard is used to protect concourrent access.
// Call Lock() for write access. RLock() for readonly access.
func (jm *JobManager) Guard() *sync.RWMutex {
	return &jm.rw
}

// PutJob add job to manager if not exist. Otherwise do nothing.
func (jm *JobManager) PutJob(id string, j job.Job, schedule *job.Schedule) bool {
	_, ok := jm.jobs[id]
	if ok {
		return false
	}

	jm.jobs[id] = j
	if schedule != nil {
		jm.schedules[id] = schedule
	}

	return true
}

// GetJob gets job using id
func (jm *JobManager) GetJob(id string) (job.Job, bool) {
	job, ok := jm.jobs[id]
	return job, ok
}

// DeleteJob delets job using id
func (jm *JobManager) DeleteJob(id string) {
	delete(jm.jobs, id)
	delete(jm.schedules, id)
}

// GetUniqueJob find the unique job using config key.
func (jm *JobManager) GetUniqueJob(configKey string) (*job.UniqueJob, bool) {
	uj, ok := jm.uniqueJobs.Load(configKey)
	if !ok {
		return nil, ok
	}
	return uj.(*job.UniqueJob), ok
}

// LoadOrStoreUniqueJob inserts a unique job if not exist
func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *job.UniqueJob) *job.UniqueJob {
	uj, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return uj.(*job.UniqueJob)
}

// DeleteUniqueJob remove unique job using config key
func (jm *JobManager) DeleteUniqueJob(configKey string) {
	jm.uniqueJobs.Delete(configKey)
}

// TryRun creates unique job and set it to running.
// If a unique job already exists, return false.
func (jm *JobManager) TryRun(j job.Job) (bool, string) {
	key := j.GetUniqueKey()
	uj := jm.LoadOrStoreUniqueJob(key, &job.UniqueJob{})
	ok := uj.SetRunning(j.ID())
	return ok, uj.JobID
}

// retry schedules the job for retry
func (jm *JobManager) retry(interval time.Duration, retryJob job.Job) {
	time.Sleep(interval)
	// Need to lock JobManager here to block concurrent submit(replace) or delete request.
	jm.rw.Lock()
	defer jm.rw.Unlock()
	id := retryJob.ID()
	currentJob, ok := jm.jobs[id]
	if !ok {
		gplog.Warn("Job %s doesn't exist anymore", id)
		return
	}
	if currentJob != retryJob {
		gplog.Warn("Job %s has been replaced, stop old schedule", id)
		return
	}

	key := currentJob.GetUniqueKey()
	uj, ok := jm.GetUniqueJob(key)
	// Pass no init options(quit-eof, force-reset) when retry.
	err := currentJob.Init(nil)
	if err != nil {
		gplog.Error("Retry job %s failed, %v", id, err)
		// Setup next round of retry.
		jm.Stop(currentJob)
		return
	}
	// Set unique job to running, SetRunning returns false if its already running
	if uj.SetRunning(currentJob.ID()) {
		go currentJob.Start(jm)
	}
}

// Stop should be called by job when it is finished or failed due to error
func (jm *JobManager) Stop(j job.Job) {
	key := j.GetUniqueKey()
	uj, ok := jm.GetUniqueJob(key)
	if !ok {
		return
	}
	uj.SetStop()

	schedule, ok := jm.schedules[j.ID()]
	if ok && j.GetStatus().Code == job.JobError {
		if schedule.Retries != 0 {
			// Decrease retry count by one if it's positive.
			// -1 is unlimited.
			if schedule.Retries > 0 {
				gplog.Info("Job %s has %d times of retry", j.ID(), schedule.Retries)
				schedule.Retries--
			}
			gplog.Info("Schedule job %s to retry in %v", j.ID(), schedule.RetryInterval)
			go jm.retry(schedule.RetryInterval, j)
		}
	}
}
