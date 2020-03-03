package job

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

// Job represents a generic gpss load job. Job manager in gpss
// server should only rely on these methods except when creating
// a new job according to config.
// TODO: Add generic InitJob method.
type Job interface {
	ID() string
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
	JobUnspecified = int(api.JobStatusCode_JOB_UNSPECIFIED)
	// JobStopped indicates a job is stopped
	JobStopped = int(api.JobStatusCode_JOB_STOPPED)
	// JobRunning indicates a job is still running
	JobRunning = int(api.JobStatusCode_JOB_RUNNING)
	// JobStopping indicates a job is stopping, not used now
	JobStopping = int(api.JobStatusCode_JOB_STOPPING)
	// JobError indicates a job is not running due a error
	JobError = int(api.JobStatusCode_JOB_ERROR)

	// StopMode enum

	// JobStopUnspecified is not used
	JobStopUnspecified = int(api.StopMode_STOP_UNSPECIFIED)
	// JobStopImmediately stops the job immediately
	JobStopImmediately = int(api.StopMode_STOP_IMMEDIATELY)
	// JobStopEOF stops the job after it reaches eof
	JobStopEOF = int(api.StopMode_STOP_EOF)
)

var (
	JobStoppedMsg = api.JobStatusCode_JOB_STOPPED.String()
	JobRunningMsg = api.JobStatusCode_JOB_RUNNING.String()
	JobErrorMsg   = api.JobStatusCode_JOB_ERROR.String()
)

// GetStopMode translates api StopMode into enum value in this package.
func GetStopMode(mode api.StopMode) int {
	switch mode {
	case api.StopMode_STOP_EOF:
		return JobStopEOF
	case api.StopMode_STOP_IMMEDIATELY:
		return JobStopImmediately
	default:
		return JobStopUnspecified
	}
}

// Info contains job information.
// TODO: remove Topic and provide method to extract
// information for specific job type.
type Info struct {
	ID       string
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
