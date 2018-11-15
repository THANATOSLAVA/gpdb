package controller

import (
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	"sync"
)

type JobManager struct {
	jobs sync.Map
	//get jobId and get job status
	uniqueJobs sync.Map
	//lock         sync.Mutex
}

func (jm *JobManager) PutJob(id string, job *kafkaload.Job) {
	jm.jobs.Store(id, job)
}

func (jm *JobManager) GetJob(id string) (*kafkaload.Job, bool) {
	job, ok := jm.jobs.Load(id)
	if !ok {
		return nil, ok
	}
	return job.(*kafkaload.Job), ok
}

func (jm *JobManager) GetUniqueJob(configKey string) (*common.UniqueJob, bool) {
	value, ok := jm.uniqueJobs.Load(configKey)
	if !ok {
		return nil, ok
	}
	return value.(*common.UniqueJob), ok
}

func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *common.UniqueJob) (*common.UniqueJob, bool) {
	value, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return value.(*common.UniqueJob), true
}

func (jm *JobManager) Run(job *kafkaload.Job) (bool, string) {
	key := common.GetConfigKey(job.Config)
	value, _ := jm.LoadOrStoreUniqueJob(key, &common.UniqueJob{})
	return value.SetRunning(job.ID), value.JobID
}

func (jm *JobManager) Stop(job *kafkaload.Job) bool {
	key := common.GetConfigKey(job.Config)
	value, ok := jm.GetUniqueJob(key)
	if !ok {
		return ok
	}
	return value.SetStop()
}
