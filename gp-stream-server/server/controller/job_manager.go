package controller

import (
	"sync"

	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
)

type JobManager struct {
	jobs sync.Map
	//get jobId and get job status
	uniqueJobs sync.Map
	//lock         sync.Mutex
}

func (jm *JobManager) PutJob(id string, job *kafkaload.Job) bool {
	_, loaded := jm.jobs.LoadOrStore(id, job)
	return !loaded
}

func (jm *JobManager) GetJob(id string) (*kafkaload.Job, bool) {
	job, ok := jm.jobs.Load(id)
	if !ok {
		return nil, ok
	}
	return job.(*kafkaload.Job), ok
}

func (jm *JobManager) GetUniqueJob(configKey string) (*common.UniqueJob, bool) {
	uj, ok := jm.uniqueJobs.Load(configKey)
	if !ok {
		return nil, ok
	}
	return uj.(*common.UniqueJob), ok
}

func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *common.UniqueJob) (*common.UniqueJob, bool) {
	uj, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return uj.(*common.UniqueJob), true
}

func (jm *JobManager) Run(job *kafkaload.Job) (bool, string) {
	key := common.GetConfigKey(job.Config)
	uj, _ := jm.LoadOrStoreUniqueJob(key, &common.UniqueJob{})
	return uj.SetRunning(job.ID), uj.JobID
}

func (jm *JobManager) Stop(job *kafkaload.Job) bool {
	key := common.GetConfigKey(job.Config)
	uj, ok := jm.GetUniqueJob(key)
	if !ok {
		return ok
	}
	return uj.SetStop()
}
