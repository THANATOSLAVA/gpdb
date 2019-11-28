package controller

import (
	"sync"

	"github.com/pivotal/gp-stream-server/server/job"
)

type JobManager struct {
	jobs map[string]job.Job
	rw   sync.RWMutex
	//get jobId and get job status
	uniqueJobs sync.Map
}

func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[string]job.Job),
	}
}

func (jm *JobManager) Guard() *sync.RWMutex {
	return &jm.rw
}

func (jm *JobManager) PutJob(id string, j job.Job) bool {
	_, ok := jm.jobs[id]
	if ok {
		return false
	}

	jm.jobs[id] = j
	return true
}

func (jm *JobManager) GetJob(id string) (job.Job, bool) {
	job, ok := jm.jobs[id]
	return job, ok
}

func (jm *JobManager) DeleteJob(id string) {
	delete(jm.jobs, id)
}

func (jm *JobManager) GetUniqueJob(configKey string) (*job.UniqueJob, bool) {
	uj, ok := jm.uniqueJobs.Load(configKey)
	if !ok {
		return nil, ok
	}
	return uj.(*job.UniqueJob), ok
}

func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *job.UniqueJob) *job.UniqueJob {
	uj, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return uj.(*job.UniqueJob)
}

func (jm *JobManager) DeleteUniqueJob(configKey string) {
	jm.uniqueJobs.Delete(configKey)
}

func (jm *JobManager) TryRun(j job.Job) (bool, string) {
	key := j.GetUniqueKey()
	uj := jm.LoadOrStoreUniqueJob(key, &job.UniqueJob{})
	runningJobID := uj.SetRunning(j.ID())
	return runningJobID == j.ID(), runningJobID
}

func (jm *JobManager) Stop(j job.Job) {
	key := j.GetUniqueKey()
	uj, ok := jm.GetUniqueJob(key)
	if !ok {
		return
	}
	uj.SetStop()
}
