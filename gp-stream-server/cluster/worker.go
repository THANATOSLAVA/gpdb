package cluster

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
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
var _ SessionHandler = (*Worker)(nil)

// Worker is grpc server to serve grpc requests from other instances
type Worker struct {
	etcd                *v3.Client
	path                Path
	local               manager.ManageInterface
	coordinator         *Coordinator
	server              *grpc.Server
	serverConfig        *common.Config
	intelligence        gpss.IntelligenceService
	jobLeaseSessionLock sync.Mutex
	jobLeaseSessions    map[string]*concurrency.Session
}

func (worker *Worker) Connected(_ *concurrency.Session) error {
	return nil
}

func (worker *Worker) Disconnected(_ *concurrency.Session) error {
	// when session is disconnected, we should clear all local jobs, so even if it rejoins the cluster later,
	// it will not affect jobs rescheduled to other instances
	worker.clearLocalJobs()
	return nil
}

func (worker *Worker) Serve(instance *Instance, port int32) error {
	worker.etcd = instance.Etcd
	worker.path = instance.Path
	worker.coordinator = instance.Coordinator
	const protocol = "tcp"
	var (
		listener net.Listener
		err      error
	)
	if listener, err = net.Listen(protocol, fmt.Sprintf(":%v", port)); err != nil {
		return err
	}
	go func() {
		_ = worker.server.Serve(listener)
	}()
	gpss.AddShutdownHook(func() {
		worker.Close()
	})
	return nil
}

func (worker *Worker) StartWorkerJob(ctx context.Context, request *api.StartWorkerJobRequest) (response *api.StartWorkerJobResponse, err error) {
	response = &api.StartWorkerJobResponse{}
	if err = worker.validatePeerIsCoordinator(request); err != nil {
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
	defer func() {
		// if there's some error when starting job, then we should also close its job lease session
		if err != nil && session != nil {
			session.Close()
		}
	}()
	if jobEntity, _, err = worker.queryJobById(ctx, request.JobId); err != nil {
		return
	}
	if job, err = jobs.Create(jobEntity.Name, jobEntity.Content,
		jobs.WithServerConfig(worker.serverConfig),
		jobs.WithGpfdistServer(gpfdist.Instance()),
		jobs.WithIntelligence(worker.intelligence),
	); err != nil {
		return
	}

	if instanceId, lease, err = worker.queryJobLease(ctx, request.JobId); err != nil {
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

	if session, err = concurrency.NewSession(worker.etcd, concurrency.WithLease(v3.LeaseID(lease))); err != nil {
		return
	}
	if _, err = worker.local.Upsert(ctx, job); err != nil {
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
	if _, err = worker.local.Start(ctx, request.JobId, opts); err != nil {
		return
	}
	worker.addJobLeaseSession(request.JobId, session)
	return
}

func (worker *Worker) ListWorkerJobs(ctx context.Context, request *api.ListWorkerJobsRequest) (response *api.ListWorkerJobsResponse, err error) {
	response = &api.ListWorkerJobsResponse{}
	if err = worker.validatePeerIsCoordinator(request); err != nil {
		return
	}
	var (
		responses []gpss.ListResponse
		results   []*api.WorkerJob
	)
	if responses, err = worker.local.ListBatch(ctx); err != nil {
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

func (worker *Worker) RemoveWorkerJob(ctx context.Context, request *api.RemoveWorkerJobRequest) (response *api.RemoveWorkerJobResponse, err error) {
	response = &api.RemoveWorkerJobResponse{}
	if err = worker.validatePeerIsCoordinator(request); err != nil {
		return
	}
	log.Infof("stop and remove job from local job manager, job:%s", request.JobId)
	worker.removeJobLeaseSession(request.JobId)
	// if job is already finished, this may return an error, but we don't care about this
	_, _ = worker.local.Stop(ctx, request.JobId)
	if _, err = worker.local.Delete(ctx, request.JobId); err != nil {
		return
	}
	return
}

func (worker *Worker) RemoveWorkerJobs(ctx context.Context, request *api.RemoveWorkerJobsRequest) (response *api.RemoveWorkerJobsResponse, err error) {
	response = &api.RemoveWorkerJobsResponse{}
	if err = worker.validatePeerIsCoordinator(request); err != nil {
		return
	}
	log.Infof("stop and remove all jobs from local job manager")

	// close all job lease sessions
	worker.clearJobLeaseSessions()

	// if job is already finished, this may return an error, but we don't care about this
	worker.local.StopAll(ctx)
	if r := worker.local.DeleteAll(ctx); len(r.FailList) > 0 {
		sb := strings.Builder{}
		for _, f := range r.FailList {
			sb.WriteString(fmt.Sprintf("error delete job from local job manager, id:%s, name:%s, err:%s\n",
				f.Info.ID, f.Info.Name, f.ErrMsg))
		}
		err = errors.New(sb.String())
		return
	}
	return
}

func (worker *Worker) Close() error {
	log.Infof("shutting down cluster worker grpc server")
	gracefulFinished := make(chan struct{})
	go func() {
		defer close(gracefulFinished)
		worker.server.GracefulStop()
	}()
	// try to graceful stop grpc server, but only wait at most 10 seconds
	select {
	case <-gracefulFinished:
		log.Infof("cluster grpc server graceful stopped")
	case <-time.After(10 * time.Second):
		worker.server.Stop()
		log.Infof("cluster grpc server stopped")
	}
	worker.clearLocalJobs()
	return nil
}

// clearLocalJobs will stop to renew all job leases and try to revoke them,
// then stop and remove all runtime jobs running on current instance
func (worker *Worker) clearLocalJobs() {
	log.Info("[cluster event] clear all local jobs on current instance")
	worker.clearJobLeaseSessions()
	worker.local.StopAll(context.Background())
	worker.local.DeleteAll(context.Background())
}

func (worker *Worker) addJobLeaseSession(jobId string, session *concurrency.Session) {
	worker.jobLeaseSessionLock.Lock()
	defer worker.jobLeaseSessionLock.Unlock()
	worker.jobLeaseSessions[jobId] = session
}

func (worker *Worker) removeJobLeaseSession(jobId string) {
	worker.jobLeaseSessionLock.Lock()
	defer worker.jobLeaseSessionLock.Unlock()
	if session, ok := worker.jobLeaseSessions[jobId]; ok {
		err := session.Close()
		if err == nil {
			log.Infof("revoke job lease, job:%s, lease:%d", jobId, session.Lease())
		} else {
			log.Warnf("error revoke job lease, will be expired later after ttl, job:%s, lease:%d, err:%v",
				jobId, session.Lease(), err)
		}
		delete(worker.jobLeaseSessions, jobId)
	}
}

func (worker *Worker) clearJobLeaseSessions() {
	worker.jobLeaseSessionLock.Lock()
	defer worker.jobLeaseSessionLock.Unlock()
	var wg sync.WaitGroup
	for k, v := range worker.jobLeaseSessions {
		wg.Add(1)
		// session.Close() will stop sending keepalive request to etcd and try to revoke the lease.
		// if current instance leaves the cluster, "revoke the lease" may cost a long time and failed finally,
		// so it's better to close sessions concurrently
		go func(jobId string, session *concurrency.Session) {
			defer wg.Done()
			err := session.Close()
			if err == nil {
				log.Infof("revoke job lease, job:%s, lease:%d", jobId, session.Lease())
			} else {
				log.Warnf("error revoke job lease, will be expired later after ttl, job:%s, lease:%d, err:%v",
					jobId, session.Lease(), err)
			}
		}(k, v)
		delete(worker.jobLeaseSessions, k)
	}
	wg.Wait()
}

func (worker *Worker) validatePeerIsCoordinator(request interface{ GetSourceInstanceId() string }) error {
	var (
		source      = request.GetSourceInstanceId()
		coordinator = worker.coordinator.CoordinatorId()
	)
	if source == coordinator {
		return nil
	}
	return errors.Errorf("reject request sent from %s, coordinator is %s", source, coordinator)
}

func (worker *Worker) queryJobById(ctx context.Context, jobId string) (*JobEntity, int64, error) {
	return queryJobById(ctx, worker.etcd, worker.path, jobId)
}

func (worker *Worker) queryJobLease(ctx context.Context, jobId string) (instanceId string, lease int64, err error) {
	var getResponse *v3.GetResponse
	if getResponse, err = worker.etcd.Get(ctx, worker.path.JobLease(jobId)); err != nil {
		log.Errorf("error query job lease of job %s, err: %v", jobId, err)
		return
	}
	if len(getResponse.Kvs) == 0 {
		return "", 0, nil
	}
	kv := getResponse.Kvs[0]
	return string(kv.Value), kv.Lease, nil
}

func NewWorker(localJobManager manager.ManageInterface, serverConfig *common.Config, intelligence gpss.IntelligenceService) *Worker {
	worker := &Worker{
		local:            localJobManager,
		serverConfig:     serverConfig,
		intelligence:     intelligence,
		jobLeaseSessions: make(map[string]*concurrency.Session),
	}
	worker.server = grpc.NewServer()
	api.RegisterClusterServer(worker.server, worker)
	reflection.Register(worker.server)
	return worker
}
