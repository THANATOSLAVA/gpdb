package gpss

import (
	"context"
)

// JobEntity represents the stored individual job.
type JobEntity struct {
	ID         string
	Name       string
	YmlContent []byte
	StatusCode int
}

// NewJobEntity creates a new instance of JobEntity
func NewJobEntity(id, name string, ymlContent []byte, statusCode int) *JobEntity {
	return &JobEntity{
		ID:         id,
		Name:       name,
		YmlContent: ymlContent,
		StatusCode: statusCode,
	}
}

// JobStoreAddRequest represents the call request parameter for JobStore.Add()
type JobStoreAddRequest struct {
	// The job ID to be added. Cannot be empty
	ID string
	// The job name
	Name string
	// The job's yaml config
	YmlContent []byte
}

// JobStoreRemoveRequest represents the call parameter for JobStore.Remove()
type JobStoreRemoveRequest struct {
	// A list of job IDs to be removed
	IDs []string
	// If All is true, all jobs will be removed and IDs are ignored.
	All bool
}

// JobStoreRemoveResponse represents the result of JobStore.Remove()
type JobStoreRemoveResponse struct {
	// The job IDs have been removed by this call
	RemovedIDs []string
	// The job IDs which are failed to be removed by this call
	FailedIDs []string
}

// JobStoreSetStatusRequest represents the call parameter for JobStore.SetStatus()
type JobStoreSetStatusRequest struct {
	ID   string
	Code int
}

// JobStoreListResponse represents the result of JobStore.List()
type JobStoreListResponse struct {
	Entities []JobEntity
}

// JobStoreService is the interface to store and retrieve serialized job information which can
// be used to resume jobs when gpss restarts.
type JobStoreService interface {
	// Add adds a job to the store with its yaml config, ID and name.
	Add(ctx context.Context, req *JobStoreAddRequest) error
	// Remove removes one/multiple jobs with all its information from store.
	Remove(ctx context.Context, req *JobStoreRemoveRequest) (*JobStoreRemoveResponse, error)
	// SetStatus sets the stored job status by the given job id.
	SetStatus(ctx context.Context, req *JobStoreSetStatusRequest) error
	// List returns all stored jobs. The JobEntity entry should at least have ID information.
	List(ctx context.Context) (*JobStoreListResponse, error)
}
