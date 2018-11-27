package controller

import (
	"sync"

	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

type JobManager struct {
	jobs map[string]*kafkaload.Job
	rw   sync.RWMutex
	//get jobId and get job status
	uniqueJobs sync.Map
}

func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[string]*kafkaload.Job),
	}
}

func (jm *JobManager) Guard() *sync.RWMutex {
	return &jm.rw
}

func (jm *JobManager) PutJob(id string, job *kafkaload.Job) bool {
	_, ok := jm.jobs[id]
	if ok {
		return false
	}

	jm.jobs[id] = job
	return true
}

func (jm *JobManager) GetJob(id string) (*kafkaload.Job, bool) {
	job, ok := jm.jobs[id]
	return job, ok
}

func (jm *JobManager) DeleteJob(id string) {
	delete(jm.jobs, id)
}

func (jm *JobManager) GetUniqueJob(configKey string) (*kafkaconfig.UniqueJob, bool) {
	uj, ok := jm.uniqueJobs.Load(configKey)
	if !ok {
		return nil, ok
	}
	return uj.(*kafkaconfig.UniqueJob), ok
}

func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *kafkaconfig.UniqueJob) (*kafkaconfig.UniqueJob, bool) {
	uj, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return uj.(*kafkaconfig.UniqueJob), true
}

func (jm *JobManager) DeleteUniqueJob(configKey string) {
	jm.uniqueJobs.Delete(configKey)
}

func (jm *JobManager) Run(job *kafkaload.Job) (bool, string) {
	key := kafkaconfig.GetConfigKey(job.Config)
	uj, _ := jm.LoadOrStoreUniqueJob(key, &kafkaconfig.UniqueJob{})
	return uj.SetRunning(job.ID), uj.JobID
}

func (jm *JobManager) Stop(job *kafkaload.Job) bool {
	key := kafkaconfig.GetConfigKey(job.Config)
	uj, ok := jm.GetUniqueJob(key)
	if !ok {
		return ok
	}
	return uj.SetStop()
}
