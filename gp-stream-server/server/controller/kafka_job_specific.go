package controller

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// errors
var (
	errListJobResponseEmpty = errors.New("list response is empty")
	errNotKafkaJob          = errors.New("not a kafka job")
)

// The RPC below is kafka job specific or unnecessary.

// GetJobStatus gets the status of the job
// TODO: removed
// use ListJobs implementation.
func (s *JobServer) GetJobStatus(ctx context.Context, req *jobapi.GetJobStatusRequest) (resp *jobapi.GetJobStatusResponse, err error) {
	ident := req.GetJobIdentifier()
	listReq := &jobapi.ListJobRequest{
		JobIdentifiers: []*jobapi.JobIdentifier{ident},
	}
	listResp, err := s.ListJobs(ctx, listReq)
	if nil != err {
		return nil, err
	}
	if nil == listResp || 0 == len(listResp.GetJobInfos()) || (nil == listResp.GetJobInfos()[0]) {
		return nil, errListJobResponseEmpty
	}
	status := listResp.GetJobInfos()[0].Status
	resp = &jobapi.GetJobStatusResponse{
		Status: status,
	}
	return resp, nil
}

// GetJobConfig gets job config
// TODO:this method is not implemented yet! Please finish it when possible
// should be removed
func (s *JobServer) GetJobConfig(ctx context.Context, req *jobapi.GetJobConfigRequest) (*jobapi.GetJobConfigResponse, error) {
	return &jobapi.GetJobConfigResponse{}, nil
}

// WaitJob waits a job to stop or error.
func (s *JobServer) WaitJob(ctx context.Context, req *jobapi.WaitJobRequest) (resp *jobapi.WaitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "WaitJob rpc failed") }()
	nameOrID := pbToJobNameOrID(req.GetJobIdentifier())
	listResp, err := s.jm.Wait(nameOrID)
	if nil != err {
		return nil, err
	}
	_, sd := listResp.GetAll()
	state, err := toStatusPB(sd)
	if nil != err {
		return nil, err
	}
	resp = &jobapi.WaitJobResponse{
		Status: state,
	}
	return
}

// GetJobPartitionStatus is only used in e2e tests, to get current offset of a kafka partition.
// TODO:  internal used, use ListJob.
func (s *JobServer) GetJobPartitionStatus(ctx context.Context, req *jobapi.GetJobPartitionStatusRequest) (resp *jobapi.GetJobPartitionStatusResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "GetJobPartitionStatus failed") }()
	id := req.GetJobId()
	listResp, err := s.jm.List(id) // make sure the job exists
	if nil != err {
		return nil, err
	}
	job, _ := listResp.GetAll()
	if !isKafkaJob(job) {
		// only kafka job has this feature
		return nil, errNotKafkaJob
	}
	kjob := materializeToKafkaJob(job)
	paid := req.GetPartitionId()
	offset, eof, err := kjob.GetJobPartitionStatus(paid)
	if nil != err {
		return nil, err
	}
	resp = &jobapi.GetJobPartitionStatusResponse{
		Offset: offset,
		Eof:    eof,
	}
	return resp, nil
}

// GetCurrentProgress implements the RPC steaming call progress
func (s *JobServer) GetCurrentProgress(req *jobapi.GetCurrentProgressRequest, server jobapi.JobService_GetCurrentProgressServer) error {
	ctx, canl := context.WithCancel(context.Background())
	defer canl()
	stream, err := s.GetProgressStream(ctx, req)
	if nil != err {
		return err
	}
	for lastProgress := range stream {
		progress, err := KafkaloadBatchProgress2APIJobPregress(lastProgress)
		gpss.Glogger.Debugf("get progress of job %s: %v, %v", req.JobIdentifier, progress, err)
		if nil != err {
			return err
		}
		err = server.Send(progress)
		if err != nil {
			// Maybe client disconnected
			return status.Error(codes.Internal, "RPC Send failed")
		}
	}
	return nil
}

// GetProgressStream return a stream channel for progress
// TODO: internal used.
func (s *JobServer) GetProgressStream(ctx context.Context, req *jobapi.GetCurrentProgressRequest) (ch <-chan *kafkaload.BatchProgress, err error) {
	defer func() { err = util.ErrWrapf(err, "GetProgressStream failed") }()
	nameOrID := pbToJobNameOrID(req.GetJobIdentifier())
	listResp, err := s.jm.List(nameOrID) // make sure the job exists
	if nil != err {
		return nil, err
	}
	job, _ := listResp.GetAll()
	if isKafkaJob(job) {
		// only kafka job has this feature
		kjob := materializeToKafkaJob(job)
		stream, err := kjob.Subscribe(ctx)
		return stream, err
	}
	// Return an empty channel for other job type,
	// it will be closed when job is stopped.
	var stream = make(chan *kafkaload.BatchProgress)
	go func() {
		_, _ = s.jm.Wait(nameOrID)
		close(stream)
	}()
	return stream, nil
}
