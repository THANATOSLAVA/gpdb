package controller

import (
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"golang.org/x/net/context"
)

type GpkafkaServer struct {
}

func (s *GpkafkaServer) SubmitJob(ctx context.Context, request *api.JobConfig) (*api.JobID, error) {
	return &api.JobID{ID: "1"}, nil
}

func (s *GpkafkaServer) RemoveJob(ctx context.Context, request *api.JobID) (*api.Empty, error) {
	return &api.Empty{}, nil
}

func (s *GpkafkaServer) ListJobID(ctx context.Context, empty *api.Empty) (*api.JobIDList, error) {
	return &api.JobIDList{}, nil
}

func (s *GpkafkaServer) GetJobConfig(ctx context.Context, job *api.JobID) (*api.JobConfig, error) {
	return &api.JobConfig{}, nil
}

func (s *GpkafkaServer) StartJob(ctx context.Context, job *api.JobID) (*api.Empty, error) {
	return &api.Empty{}, nil
}

func (s *GpkafkaServer) StopJob(ctx context.Context, job *api.JobID) (*api.Empty, error) {
	return &api.Empty{}, nil
}

func (s *GpkafkaServer) GetJobStatus(ctx context.Context, job *api.JobID) (*api.JobStatus, error) {
	return &api.JobStatus{}, nil
}

func (s *GpkafkaServer) GetJobHistory(*api.HistoryRequest, api.Gpkafka_GetJobHistoryServer) error {
	return nil
}
func (s *GpkafkaServer) GetCurrentProgress(job *api.JobID, server api.Gpkafka_GetCurrentProgressServer) error {
	return nil
}
