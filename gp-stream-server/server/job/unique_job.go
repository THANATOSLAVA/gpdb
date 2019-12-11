package job

import (
	"sync"
)

type UniqueJob struct {
	running bool
	JobID   string
	m       sync.Mutex
}

func (uj *UniqueJob) SetRunning(jobID string) bool {
	uj.m.Lock()
	defer uj.m.Unlock()
	if !uj.running {
		uj.running = true
		uj.JobID = jobID
		return true
	}
	return false
}

func (uj *UniqueJob) SetStop() {
	uj.m.Lock()
	defer uj.m.Unlock()
	uj.running = false
	uj.JobID = ""
}
