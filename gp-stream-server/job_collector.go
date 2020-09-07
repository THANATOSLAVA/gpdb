package gpss

import (
	"context"
	"errors"
)

// errors
var (
	ErrorUnknownJobCollectType = errors.New("unknown job collect type")
)

// JobCollectType is type of job collect.
type JobCollectType string

// Collect type enum
const (
	JobCollectTypeTotal   JobCollectType = "jobs_total"
	JobCollectTypeRunning JobCollectType = "jobs_running"
)

// JobCollectRequest is request type of JobCollectService.
type JobCollectRequest struct {
	jcType JobCollectType
}

// GetJobCollectType returns the type.
func (jcr *JobCollectRequest) GetJobCollectType() JobCollectType {
	return jcr.jcType
}

// NewJobCollectRequest returns a JobCollectRequest
// all params should use the corresponding consts.
func NewJobCollectRequest(jcType JobCollectType) *JobCollectRequest {
	return &JobCollectRequest{
		jcType: jcType,
	}
}

// JobCollectService is a collector of gpss job metrics.
type JobCollectService interface {
	// Inc increases a metric
	Inc(ctx context.Context, incRequest *JobCollectRequest) error
	// Dec decreases a metric
	Dec(ctx context.Context, decRequest *JobCollectRequest) error
}
