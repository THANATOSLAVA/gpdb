package job

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
)

// Job represents a generic gpss load job. Job manager in gpss
// server should only rely on these methods except when creating
// a new job according to config.
// TODO: Add generic InitJob method.
type Job interface {
	GetName() string
	GetUniqueKey() string
	GetInfo() Info
	GetStatus() Status
	Init(interface{}) error
	Start(StopCallback)
	Stop(int) Status
	Wait() Status
}

// NewJobID generates a random job id
func NewJobID() string {
	buffer := make([]byte, 16)
	n, err := rand.Read(buffer)
	if n != 16 || err != nil {
		panic("Can't generate ID")
	}
	return hex.EncodeToString(buffer)
}

// Status contains job status and last change time
type Status struct {
	Code       int
	ChangeTime time.Time
	ErrMsg     string
}

const (
	// JobStatusCode enum

	// JobUnspecified is not used
	JobUnspecified = int(jobapi.JobStatusCode_JOB_UNSPECIFIED)
	// JobStopped indicates a job is stopped
	JobStopped = int(jobapi.JobStatusCode_JOB_STOPPED)
	// JobRunning indicates a job is still running
	JobRunning = int(jobapi.JobStatusCode_JOB_RUNNING)
	// JobError indicates a job is not running due a error
	JobError = int(jobapi.JobStatusCode_JOB_ERROR)
)

// StopMode
// TODO disable or remove stop eof
const (
	// JobStopUnspecified is not used
	JobStopUnspecified = iota
	// JobStopImmediately stops the job immediately
	JobStopImmediately
	// JobStopEOF stops the job after it reaches eof
	JobStopEOF
)

var (
	JobStoppedMsg = jobapi.JobStatusCode_JOB_STOPPED.String()
	JobRunningMsg = jobapi.JobStatusCode_JOB_RUNNING.String()
	JobErrorMsg   = jobapi.JobStatusCode_JOB_ERROR.String()
)

// Info contains job information.
// TODO: remove Topic and provide method to extract
// information for specific job type.
type Info struct {
	ID       string
	Name     string
	Host     string
	Port     int32
	User     string
	Database string
	Schema   string
	Table    string
	Filter   string
	Topic    string
	Status   *Status
}

// StopCallback is called by a job when it finishes or fails.
type StopCallback interface {
	Stop(j Job)
}

type Schedule struct {
	RetryInterval time.Duration
	Retries       int
}
