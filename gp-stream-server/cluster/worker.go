package cluster

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/manager"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/loader/jobs"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ api.ClusterServer = (*Worker)(nil)

// Worker is grpc server to serve grpc requests from other instances
type Worker struct {
	etcd         *v3.Client
	path         Path
	local        manager.ManageInterface
	coordinator  *Coordinator
	server       *grpc.Server
	serverConfig *common.Config
	intelligence gpss.IntelligenceService
}

func (s *Worker) Serve(port int32) error {
	const protocol = "tcp"
	var (
		listener net.Listener
		err      error
	)
	if listener, err = net.Listen(protocol, fmt.Sprintf(":%v", port)); err != nil {
		return err
	}
	go s.server.Serve(listener)
	return nil
}

func (s *Worker) StartWorkerJob(ctx context.Context, request *api.StartWorkerJobRequest) (response *api.StartWorkerJobResponse, err error) {
	response = &api.StartWorkerJobResponse{}
	if err = s.validatePeerIsCoordinator(request); err != nil {
		return
	}
	var (
		jobEntity   *JobEntity
		job         gpss.Job
		instanceId  string
		lease       int64
		session     *concurrency.Session
		quitAtEOF   bool
		skipExplain bool
	)
	if jobEntity, _, err = s.queryJobById(ctx, request.JobId); err != nil {
		return
	}
	if job, err = jobs.Create(jobEntity.Name, jobEntity.Content,
		jobs.WithServerConfig(s.serverConfig),
		jobs.WithGpfdistServer(gpfdist.Instance()),
		jobs.WithIntelligence(s.intelligence),
	); err != nil {
		return
	}

	if instanceId, lease, err = s.queryJobLease(ctx, request.JobId); err != nil {
		return
	}
	if instanceId == "" {
		err = errors.Errorf("job lease does not exist, job: %s", request.JobId)
		return
	}
	if instanceId != request.TargetInstanceId {
		err = errors.Errorf("job lease is not granted to current instance, current: %s, granted: %s",
			request.TargetInstanceId, instanceId)
		return
	}

	if jobEntity.Options.QuitAtEOF {
		quitAtEOF = true
	}
	if jobEntity.Options.SkipExplain {
		skipExplain = true
	}

	if session, err = concurrency.NewSession(s.etcd, concurrency.WithLease(v3.LeaseID(lease))); err != nil {
		return
	}
	if _, err = s.local.Upsert(ctx, job); err != nil {
		return
	}

	// we start a job with local manager, the run context of the job is etcd session context,
	// that is, once the instance detects the etcd session is expired, the job should stop running,
	// then the job can be scheduled on another instance safely
	opts := &gpss.JobInitOptions{
		QuitAtEOF:   quitAtEOF,
		SkipExplain: skipExplain,
		RunCtx:      sessionContext(session),
	}
	if _, err = s.local.Start(ctx, request.JobId, opts); err != nil {
		return
	}
	return
}

func (s *Worker) ListWorkerJobs(ctx context.Context, request *api.ListWorkerJobsRequest) (response *api.ListWorkerJobsResponse, err error) {
	response = &api.ListWorkerJobsResponse{}
	if err = s.validatePeerIsCoordinator(request); err != nil {
		return
	}
	var (
		responses []gpss.ListResponse
		results   []*api.WorkerJob
	)
	if responses, err = s.local.ListBatch(ctx); err != nil {
		return
	}
	for _, response := range responses {
		info := response.Job.GetInfo()
		status := response.SD
		job := api.WorkerJob{
			Id:     info.ID,
			Name:   info.Name,
			Status: int32(status.Status),
			Msg:    status.Msg,
			Time:   timestamppb.New(status.UpdatedAt),
		}
		results = append(results, &job)
	}
	response.Jobs = results
	return
}

func (s *Worker) RemoveWorkerJob(ctx context.Context, request *api.RemoveWorkerJobRequest) (response *api.RemoveWorkerJobResponse, err error) {
	response = &api.RemoveWorkerJobResponse{}
	if err = s.validatePeerIsCoordinator(request); err != nil {
		return
	}
	log.Infof("stop and remove job from local job manager, job:%s", request.JobId)
	// if job is already finished, this may return an error, but we don't care about this
	s.local.Stop(ctx, request.JobId)
	if _, err = s.local.Delete(ctx, request.JobId); err != nil {
		return
	}
	err = s.revokeJobLease(ctx, request.JobId)
	return
}

func (s *Worker) RemoveWorkerJobs(ctx context.Context, request *api.RemoveWorkerJobsRequest) (response *api.RemoveWorkerJobsResponse, err error) {
	response = &api.RemoveWorkerJobsResponse{}
	if err = s.validatePeerIsCoordinator(request); err != nil {
		return
	}
	log.Infof("stop and remove all jobs from local job manager")

	var jobs []gpss.ListResponse
	if jobs, err = s.local.ListBatch(ctx); err != nil {
		return
	}
	// if job is already finished, this may return an error, but we don't care about this
	s.local.StopAll(ctx)
	if r := s.local.DeleteAll(ctx); len(r.FailList) > 0 {
		sb := strings.Builder{}
		for _, f := range r.FailList {
			sb.WriteString(fmt.Sprintf("error delete job from local job manager, id:%s, name:%s, err:%s\n",
				f.Info.ID, f.Info.Name, f.ErrMsg))
		}
		err = errors.New(sb.String())
		return
	}

	// revoke all jobs leases
	for _, job := range jobs {
		if err = s.revokeJobLease(ctx, job.Job.GetInfo().ID); err != nil {
			return
		}
	}
	return
}

func (s *Worker) Close() error {
	log.Infof("shutting down cluster worker grpc server")
	gracefulFinished := make(chan struct{})
	go func() {
		defer close(gracefulFinished)
		s.server.GracefulStop()
	}()
	// try to graceful stop grpc server, but only wait at most 10 seconds
	select {
	case <-gracefulFinished:
		log.Infof("cluster grpc server graceful stopped")
	case <-time.After(10 * time.Second):
		s.server.Stop()
		log.Infof("cluster grpc server stopped")
	}
	return nil
}

func (s *Worker) validatePeerIsCoordinator(request interface{ GetSourceInstanceId() string }) error {
	var (
		source      = request.GetSourceInstanceId()
		coordinator = s.coordinator.CoordinatorId()
	)
	if source == coordinator {
		return nil
	}
	return errors.Errorf("reject request sent from %s, coordinator is %s", source, coordinator)
}

func (s *Worker) queryJobById(ctx context.Context, jobId string) (*JobEntity, int64, error) {
	return queryJobById(ctx, s.etcd, s.path, jobId)
}

func (s *Worker) queryJobLease(ctx context.Context, jobId string) (instanceId string, lease int64, err error) {
	var getResponse *v3.GetResponse
	if getResponse, err = s.etcd.Get(ctx, s.path.JobLease(jobId)); err != nil {
		log.Errorf("error query job lease of job %s, err: %v", jobId, err)
		return
	}
	if len(getResponse.Kvs) == 0 {
		return "", 0, nil
	}
	kv := getResponse.Kvs[0]
	return string(kv.Value), kv.Lease, nil
}

func (s *Worker) revokeJobLease(ctx context.Context, jobId string) error {
	var (
		instanceId string
		lease      int64
		err        error
	)
	if instanceId, lease, err = s.queryJobLease(ctx, jobId); err != nil {
		return err
	}
	if instanceId == s.coordinator.instanceId {
		if _, err = s.etcd.Revoke(ctx, v3.LeaseID(lease)); err != nil {
			return err
		}
	}
	return nil
}

func NewWorker(etcd *v3.Client, path Path, localJobManager manager.ManageInterface, coordinator *Coordinator, serverConfig *common.Config, intelligence gpss.IntelligenceService) *Worker {
	worker := &Worker{
		etcd:         etcd,
		path:         path,
		local:        localJobManager,
		coordinator:  coordinator,
		serverConfig: serverConfig,
		intelligence: intelligence,
	}
	worker.server = grpc.NewServer()
	api.RegisterClusterServer(worker.server, worker)
	reflection.Register(worker.server)
	return worker
}
