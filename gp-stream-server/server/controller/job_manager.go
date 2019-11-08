package controller

import (
	"sync"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
)

type JobManager struct {
	jobs map[string]*kafkaload.KafkaJob
	rw   sync.RWMutex
	//get jobId and get job status
	uniqueJobs sync.Map
}

func NewJobManager() *JobManager {
	return &JobManager{
		jobs: make(map[string]*kafkaload.KafkaJob),
	}
}

func (jm *JobManager) Guard() *sync.RWMutex {
	return &jm.rw
}

func (jm *JobManager) PutJob(id string, job *kafkaload.KafkaJob) bool {
	_, ok := jm.jobs[id]
	if ok {
		return false
	}

	jm.jobs[id] = job
	return true
}

func (jm *JobManager) GetJob(id string) (*kafkaload.KafkaJob, bool) {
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

func (jm *JobManager) LoadOrStoreUniqueJob(configKey string, uniqueJob *kafkaconfig.UniqueJob) *kafkaconfig.UniqueJob {
	uj, _ := jm.uniqueJobs.LoadOrStore(configKey, uniqueJob)
	return uj.(*kafkaconfig.UniqueJob)
}

func (jm *JobManager) DeleteUniqueJob(configKey string) {
	jm.uniqueJobs.Delete(configKey)
}

func (jm *JobManager) TryRun(job *kafkaload.KafkaJob) (bool, string) {
	key := kafkaconfig.GetConfigKey(job.Config)
	uj := jm.LoadOrStoreUniqueJob(key, &kafkaconfig.UniqueJob{})
	runningJobID := uj.SetRunning(job.ID)
	return runningJobID == job.ID, runningJobID
}

func (jm *JobManager) Stop(job *kafkaload.KafkaJob) {
	key := kafkaconfig.GetConfigKey(job.Config)
	uj, ok := jm.GetUniqueJob(key)
	if !ok {
		return
	}
	uj.SetStop()
}
