package gpss

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc"
	"gopkg.in/yaml.v2"
)

var _ Job = (*SimpleJob)(nil)

// Job represents a generic gpss load job.
// Job is operated by Manager with a super set of Desc which
// describes Job's runtime information.
// Job implementations shouldn't care about the status.
// Job's status is maintained by Manager through the interface functions.
type Job interface {
	// GetInfo return the job info.
	// It's convenient to get all job infos that are immutable
	// after instance is created by combining them into just one struct.
	// The status is maintained outside too, but it will be changed by
	// the behavior of Job functions.See JobInfo comments below.
	GetInfo() JobInfo

	// Prepare gives Job a chance to prepare sth (ex: check the db connection) which
	// helps to return early for the caller before doing the real work.
	// Return nil means that job is ready to work.
	// This is a no-blocking functions and should return as soon as possible.
	// If you want the job to do the real work, use the Do below.
	Prepare(ctx context.Context, initOptions interface{}) error

	// Do Calling this function will make Job do the real work until finish.
	// In other words this is a blocking function, returning sth means job is not running.
	// Return nil means that job is finished or stopped normally.
	// Return error means that there is error during the process.
	// Caution: the context is critical here, it's a signal to tell the job to
	// stop doing work.
	// Job should return as soon as possible if context is done.
	// If ctx is done, should return ErrStoppedByUser which implies job is stopped by user.
	Do(ctx context.Context) error
	// DryRun prints the sql to be executed but do not execute any writable sql
	// each job should support DryRun
	DryRun(req interface{}, stream grpc.ServerStream) error

	// GetJobExecSummary returns the current job execution summary, such as total affected/rejected rows
	GetJobExecSummary() JobExecSummary
}

type SimpleJob struct {
	Info             JobInfo
	Status           int
	StatusUpdateTime int64
	Message          string
}

func (s *SimpleJob) GetInfo() JobInfo {
	return s.Info
}

func (s *SimpleJob) Prepare(_ context.Context, _ interface{}) error {
	panic("simple job does not support method: Prepare")
}

func (s *SimpleJob) Do(_ context.Context) error {
	panic("simple job does not support method: Do")
}

func (s *SimpleJob) DryRun(_ interface{}, _ grpc.ServerStream) error {
	panic("simple job does not support method: DryRun")
}

func (s *SimpleJob) GetJobExecSummary() JobExecSummary {
	panic("simple job does not support method: GetJobExecSummary")
}

// Description desc a job's sql plan
type Description struct {
	JobID   string
	JobName string
	JobType string
	Result  string
}

// JobInitOptions represent options for job init
type JobInitOptions struct {
	QuitAtEOF   bool
	OffsetType  int
	OffsetValue string
	SkipExplain bool
}

// JobExecSummary contains Affected rows and Rejected rows after execution of sql
type JobExecSummary struct {
	TotalAffectedRows int64
	TotalRejectedRows int64
}

// Yaml Serialize the struct Description in Yaml form
func (d *Description) Yaml() (string, error) {
	got, err := yaml.Marshal(d)
	return string(got), err
}

// ErrStoppedByUser means job is stopped by user
var ErrStoppedByUser = errors.New("job is stopped by user")

// JobInfo contains general job info
// Why there is no job status field in JobInfo?
// We use Manager to operate the Job and maintain the status of a job.
// If status is maintained by the Job itself, there must be a way to pass
// the status to outside to notify the Manager.
// Besides, not all job's status can be set by Job itself.
// And, any jobs' behaviors should be same if they implement the same interface.
// ex: if Job_1's Do returns an error and another
//
//	Job_2's Do returns an error, then the status of Job_1 and Job_2
//
// should be error, but not determined by Job itself.
// Although, we can set the status through the pointer returned by GetInfo(),
// that will add a function call which is unnecessary.
// Job implementations don't need to care about what status it should be.
// All answers are in the functions of Job interface.
type JobInfo struct {
	Type JobType
	Name string
	ID   string
	Yaml []byte

	// MaxRetries = n
	// n < 0 : retry forever
	// n = 0 : no retry
	// n > 0 : retry n times
	MaxRetries              int
	RetryInterval           time.Duration
	RunningDuration         time.Duration
	AutoStopRestartInterval time.Duration
	MaxRestartTimes         int
	QuitAtEOFAfter          string
	// true : reset used retry times to 0
	NeedResetRetryTimes bool
	Command             string
	Workdir             string
	Timeout             time.Duration
}

// JobType is enum of job type
type JobType int

//go:generate stringer -type JobType -linecomment -output job_type_string.go

// current job types
const (
	JobTypeUnknown JobType = iota // unknown
	// JobTypeForeignSourceKafka is job which loads data from kafka to greenplum
	JobTypeForeignSourceKafka // kafka-source
	// JobTypeForeignSourceFile is job which loads data from file to greenplum
	JobTypeForeignSourceFile // file-source
	// JobTypeForeignSourceRabbitMQ is job which loads data from rabbitmq to greenplum
	JobTypeForeignSourceRabbitMQ // rabbitmq-source
	// JobTypeForeignSourceS3 is job which loads data from s3 to greenplum
	JobTypeForeignSourceS3 // S3-source

	// JobTypeForeignTargetFile is job which unloads data from greenplum to file
	JobTypeForeignTargetFile // file-target
)

// ErrUnknownJobType for easy test.
var ErrUnknownJobType = errors.New("unknown job type")

// JobStatus is uniform status of job
type JobStatus int

// JobStatus definition
//
//go:generate stringer -type JobStatus -output job_string.go
const (
	JobStatusUnspecified JobStatus = iota // internal used, it means the job's status is not critical
	JobStatusStopped                      // job is stopped by user
	JobStatusRunning                      // job is running
	JobStatusError                        // job is error
	JobStatusSubmitted                    // job is just submitted
	JobStatusRemoved                      // job is just removed
	JobStatusSuccess                      // job finished successfully
	JobStatusPending                      // job is pending
)

// UnknownRows is -1, which indicates rows count is unknown yet
const UnknownRows = -1

// ExtChannelRequest is request of ExternalTableChannelService
type ExtChannelRequest struct {
	// used for all methods
	TargetTable string
	ExtTable    string
	// used to create external table
	Location string
	Format   string
}

// ExternalTableChannelService is the way to load data into gpdb using external table.
type ExternalTableChannelService interface {
	CreateExternalTable(ctx context.Context, request ExtChannelRequest) error // this function will drop external table if it exists
	InsertFromExternalTable(ctx context.Context, request ExtChannelRequest) error
	Clean() // clean resources: close db
}

// job status msg
const (
	StatusMsgSubmitted = "job is submitted"
	StatusMsgRunning   = "job is running"
	StatusMsgStopped   = "job is stopped"
	StatusMsgSuccess   = "job finished successfully"
)

// StatusDesc is super set of gpss.JobStatus.
// It describes the job status' change time and related messages.
type StatusDesc struct {
	Status    JobStatus // use gpss.JobStatus instead of job.Status
	UpdatedAt time.Time // the timestamp status changed
	Msg       string    // the message status changed
}

// Set set the attributes in struction StatusDesc
func (s *StatusDesc) Set(status JobStatus, msg string) {
	s.Status = status
	s.Msg = msg
	s.UpdatedAt = time.Now()
}

// BatchOperationResponse is the operation response of batch job operations.
type BatchOperationResponse struct {
	SuccessList []OperationResponse // there will be no error in  OperationResponse of this list
	FailList    []OperationResponse
}

// GetList returns success list and fail list
func (batch BatchOperationResponse) GetList() (successList, failList []OperationResponse) {
	return batch.SuccessList, batch.FailList
}

// OperationResponse represents a single response of job operation.
type OperationResponse struct {
	Info   JobInfo
	ErrMsg string
}

// GetAll returns all the info of OperationResponse.
func (resp OperationResponse) GetAll() (JobInfo, string) {
	return resp.Info, resp.ErrMsg
}

// ListResponse represents the response beyonds JobInfo, including
// job status.
type ListResponse struct {
	Job Job
	SD  StatusDesc
}

// GetAll returns all the info of ListResponse.
func (resp ListResponse) GetAll() (Job, StatusDesc) {
	return resp.Job, resp.SD
}
