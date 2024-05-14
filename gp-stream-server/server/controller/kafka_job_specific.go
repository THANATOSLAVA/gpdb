package controller

import (
	"context"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/loader/common"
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
func (s *JobServer) GetJobStatus(ctx context.Context, req *api.GetJobStatusRequest) (resp *api.GetJobStatusResponse, err error) {
	ident := req.GetJobIdentifier()
	listReq := &api.ListJobRequest{
		JobIdentifiers: []*api.JobIdentifier{ident},
	}
	listResp, err := s.ListJobs(ctx, listReq)
	if nil != err {
		return nil, err
	}
	if nil == listResp || 0 == len(listResp.GetJobInfos()) || (nil == listResp.GetJobInfos()[0]) {
		return nil, errListJobResponseEmpty
	}
	status := listResp.GetJobInfos()[0].Status
	resp = &api.GetJobStatusResponse{
		Status: status,
	}
	return resp, nil
}

// WaitJob waits a job to stop or error.
func (s *JobServer) WaitJob(ctx context.Context, req *api.WaitJobRequest) (resp *api.WaitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "WaitJob rpc failed") }()
	nameOrID := pbToJobNameOrID(req.GetJobIdentifier())
	listResp, err := s.jm.Wait(ctx, nameOrID)
	if nil != err {
		return nil, err
	}
	_, sd := listResp.GetAll()
	state, err := toStatusPB(sd)
	if nil != err {
		return nil, err
	}
	resp = &api.WaitJobResponse{
		Status: state,
	}
	return
}

// GetJobPartitionStatus is only used in e2e tests, to get current offset of a kafka partition.
// TODO:  internal used, use ListJob.
func (s *JobServer) GetJobPartitionStatus(ctx context.Context, req *api.GetJobPartitionStatusRequest) (resp *api.GetJobPartitionStatusResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "GetJobPartitionStatus failed") }()
	id := req.GetJobId()
	listResp, err := s.jm.List(ctx, id) // make sure the job exists
	if nil != err {
		return nil, err
	}
	job, _ := listResp.GetAll()
	if !isForeignSourceKafkaJob(job) {
		// only kafka job has this feature
		return nil, errNotKafkaJob
	}
	paid := req.GetPartitionId()
	offset, eof, err := job.(*kafkaload.KafkaJob).GetJobPartitionStatus(paid)
	if nil != err {
		return nil, err
	}
	resp = &api.GetJobPartitionStatusResponse{
		Offset: offset,
		Eof:    eof,
	}
	return resp, nil
}

// GetCurrentProgress implements the RPC steaming call progress
func (s *JobServer) GetCurrentProgress(req *api.GetCurrentProgressRequest, server api.JobService_GetCurrentProgressServer) error {
	ctx, canl := context.WithCancel(context.Background())
	defer canl()
	stream, err := s.GetProgressStream(ctx, req)
	if nil != err {
		return err
	}
	for lastProgress := range stream {
		progress, err := KafkaLoadBatchProgress2APIJobProgress(lastProgress)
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
func (s *JobServer) GetProgressStream(ctx context.Context, req *api.GetCurrentProgressRequest) (ch <-chan *common.BatchProgress, err error) {
	defer func() { err = util.ErrWrapf(err, "GetProgressStream failed") }()
	nameOrID := pbToJobNameOrID(req.GetJobIdentifier())
	listResp, err := s.jm.List(ctx, nameOrID) // make sure the job exists
	if nil != err {
		return nil, err
	}
	job, _ := listResp.GetAll()
	if isForeignSourceKafkaJob(job) {
		job.(*kafkaload.KafkaJob).Lock()
		defer job.(*kafkaload.KafkaJob).Unlock()
		return job.(*kafkaload.KafkaJob).Subscribe(ctx)
	}
	if isForeignSourceRabbitMQJob(job) {
		job.(*common.ForeignSourceGreenplumTargetJob).Lock()
		defer job.(*common.ForeignSourceGreenplumTargetJob).Unlock()
		return job.(*common.ForeignSourceGreenplumTargetJob).Subscribe(ctx)
	}
	// Return an empty channel for other job type,
	// it will be closed when job is stopped.
	var stream = make(chan *common.BatchProgress)
	go func() {
		_, _ = s.jm.Wait(ctx, nameOrID)
		close(stream)
	}()
	return stream, nil
}
