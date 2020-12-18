package gpss

// JobStatus is uniform status of job
type JobStatus int

//go:generate stringer -type JobStatus -output job_string.go
// JobStatus definition
const (
	JobStatusUnspecified JobStatus = iota // internal used, it means the job's status is not critical
	JobStatusStopped                      // job is stopped, by command or a job is finished
	JobStatusRunning                      // job is running
	JobStatusError                        // job is error
	JobStatusSubmitted                    // internal used, job is just submitted
	JobStatusRemoved                      // internal used, job is just removed
)

// JobYamlProvider is a temporary interface
// to make it easier to test when using job's yaml.
// Current JobManager is too heavy, we should remove this interface
// when JobManager is decoupled from other modules.
type JobYamlProvider interface {
	GetYaml(JobID string) ([]byte, error)
}
