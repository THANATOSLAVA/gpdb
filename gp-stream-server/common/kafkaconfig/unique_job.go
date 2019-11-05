package kafkaconfig

import (
	"sync"
)

type UniqueJob struct {
	running bool
	JobID   string
	m       sync.Mutex
}

func (uj *UniqueJob) SetRunning(jobID string) string {
	uj.m.Lock()
	defer uj.m.Unlock()
	if !uj.running {
		uj.running = true
		uj.JobID = jobID
	}
	return uj.JobID
}

func (uj *UniqueJob) SetStop() {
	uj.m.Lock()
	defer uj.m.Unlock()
	uj.running = false
	uj.JobID = ""
}
