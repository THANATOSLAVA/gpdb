package kafkaconfig

import (
	"sync/atomic"
)

type UniqueJob struct {
	status int32
	JobID  string
}

func (uj *UniqueJob) SetRunning(jobID string) bool {
	running := atomic.CompareAndSwapInt32(&uj.status, 0, 1)
	if running {
		uj.JobID = jobID
	}
	return running
}

func (uj *UniqueJob) SetStop() bool {
	stopped := atomic.CompareAndSwapInt32(&uj.status, 1, 0)
	if stopped {
		uj.JobID = ""
	}
	return stopped
}
