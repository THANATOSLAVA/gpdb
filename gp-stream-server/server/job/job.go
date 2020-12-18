package job

import (
	"crypto/rand"
	"encoding/hex"
	"time"

	"github.com/golang/protobuf/ptypes"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// Job represents a generic gpss load job. Job manager in gpss
// server should only rely on these methods except when creating
// a new job according to config.
// TODO: Add generic InitJob method.
type Job interface {
	GetName() string
	GetUniqueKey() string
	GetInfo() (Info, error)
	Init(interface{}) error
	Start(StopCallback)
	Stop(int)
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

// PB returns proto.JobStatus
func (s Status) PB() (js *jobapi.JobStatus, err error) {
	defer func() { err = util.ErrWrapf(err, "PB failed") }()
	ts, err := ptypes.TimestampProto(s.ChangeTime)
	if nil != err {
		return
	}
	js = &jobapi.JobStatus{
		Code: jobapi.JobStatusCode(s.Code),
		Msg:  s.ErrMsg,
		Time: ts,
	}
	return
}

// JobStatusCode enum, keep the same order with gpss.JobStatus!
const (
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
	// JobStoppedMsg is string of JOB_STOPPED
	JobStoppedMsg = jobapi.JobStatusCode_JOB_STOPPED.String()

	// JobRunningMsg is string of JOB_RUNNING
	JobRunningMsg = jobapi.JobStatusCode_JOB_RUNNING.String()

	// JobErrorMsg is string of JOB_ERROR
	JobErrorMsg = jobapi.JobStatusCode_JOB_ERROR.String()
)

// Info contains job information.
type Info struct {
	PB          *jobapi.JobInfo
	YamlContent []byte
}

// GetPB redacts password from target
func (i Info) GetPB() *jobapi.JobInfo {
	i.PB.Target.GetGpdb().Password = ""
	return i.PB
}

// StopCallback is called by a job when it finishes or fails.
type StopCallback interface {
	Stop(j Job, msg string)
}

// Schedule is used for job fail auto retry.
type Schedule struct {
	RetryInterval time.Duration
	Retries       int
}
