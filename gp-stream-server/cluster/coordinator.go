package cluster

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"go.uber.org/multierr"
)

var _ SessionHandler = (*Coordinator)(nil)

type Coordinator struct {
	mu             sync.Mutex
	instanceId     string
	path           Path
	configInformer *ConfigInformer
	etcd           *v3.Client
	coordinatorId  string
	clientProxy    *ClientProxy
}

func (c *Coordinator) Connected(session *concurrency.Session) error {
	var (
		ctx      = sessionContext(session)
		election = concurrency.NewElection(session, c.path.Coordinator())
	)
	// start to campaign coordinator
	go c.campaign(ctx, election)
	// watch coordinator changes
	go c.watchCoordinator(ctx, election)
	return nil
}

func (c *Coordinator) Disconnected(_ *concurrency.Session) error {
	// nothing to do
	return nil
}

func (c *Coordinator) IsCoordinator() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coordinatorId == c.instanceId
}

func (c *Coordinator) CoordinatorId() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.coordinatorId
}

func (c *Coordinator) campaign(ctx context.Context, election *concurrency.Election) {
	log.Infof("start campaigning coordinator")
	// as long as session is not expired, try to campaign coordinator
	for ctx.Err() == nil {
		var (
			gr  *v3.GetResponse
			err error
		)
		// block until we become leader or encounter some errors
		if err = election.Campaign(ctx, c.instanceId); err != nil {
			log.Errorf("error campaign coordinator, err:%v", err)
			time.Sleep(time.Second)
			continue
		}
		if gr, err = election.Leader(context.Background()); err != nil || len(gr.Kvs) == 0 {
			log.Errorf("error get current coordinator, err:%v", err)
			time.Sleep(time.Second)
			continue
		}
		// we're leader now, quit campaigning
		if c.instanceId == string(gr.Kvs[0].Value) {
			break
		}
	}
	log.Infof("stop campaigning coordinator")
}

// watchCoordinator watches coordinator updates, and update c.coordinatorId
func (c *Coordinator) watchCoordinator(ctx context.Context, election *concurrency.Election) {
	log.Infof("start watching coordinator")
	ch := election.Observe(ctx)
	// ch will be closed if ctx is canceled
	for response := range ch {
		if len(response.Kvs) == 0 {
			continue
		}
		if c.updateCoordinatorId(string(response.Kvs[0].Value)) {
			go c.periodicInspection(ctx)
		}
	}
	// maybe our session is expired, we don't know who is coordinator now
	// so unset coordinator until session is reconnected
	c.updateCoordinatorId("")
	log.Infof("stop watching coordinator")
}

func (c *Coordinator) updateCoordinatorId(coordinatorId string) (promoted bool) {
	if coordinatorId != "" {
		log.Infof("[cluster event] coordinator changed, coordinator:%s", coordinatorId)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	current := c.coordinatorId
	c.coordinatorId = coordinatorId
	if current == c.instanceId && coordinatorId != c.instanceId {
		// we're coordinator before update and will lose coordinator after update
		log.Infof("[cluster event] instance is demoted to worker")
		return false
	} else if current != c.instanceId && coordinatorId == c.instanceId {
		// we're not coordinator before update and will become coordinator after update
		log.Infof("[cluster event] instance is promoted to coordinator")
		return true
	}
	return false
}

func (c *Coordinator) periodicInspection(ctx context.Context) {
	var (
		err   error
		round int64

		// forceGlobalRescheduling indicates a global rescheduling must be performed, it may be true when:
		// 1.a worker is promoted to coordinator right now, it should perform a global rescheduling to init cluster;
		// 2.last global rescheduling is unfinished, maybe it is interrupted by some errors, so we should continue;
		forceGlobalRescheduling = true

		// instances = workers + coordinator
		instances []*InstanceEntity
		workers   []*InstanceEntity

		// we classify jobs from different perspectives
		// runtimeJobs:  collected from workers runtime, they are the actual dynamic runtime jobs in cluster
		// storedJobs: 	 stored in etcd, they are the static status of jobs
		runtimeJobs map[string]*JobEntity
		storedJobs  map[string]*JobEntity

		instanceEvents        v3.WatchChan
		jobEvents             v3.WatchChan
		watchCtx, cancelWatch = context.WithCancel(ctx) //nolint:all
	)
	defer cancelWatch()
	for {
		cancelWatch()
		// we met some error in prev loop, before we start next retrying, wait 1 second and reset err
		if err != nil {
			time.Sleep(time.Second)
		}
		round++
		if !c.IsCoordinator() {
			log.Infof("stop periodic inspection")
			return
		}
		log.Infof("start periodic inspection, round:%d", round)

		// 1. list all available instances from etcd
		if instances, workers, err = c.queryInstances(ctx); err != nil {
			continue
		}

		// 2. list all jobs from etcd
		if storedJobs, err = c.queryJobs(ctx); err != nil {
			continue
		}

		// 3. send rpc to all instances to collect jobs running on them
		if runtimeJobs, err = c.collectRuntimeJobs(ctx, instances); err != nil {
			continue
		}

		// 4. init scheduler
		threshold := c.configInformer.GetIntConfig(ConfigSchedulerGlobalReschedulingThreshold)
		if forceGlobalRescheduling {
			threshold = -1
		}
		scheduler := NewScheduler(workers, threshold)

		// 5. process running/incoming jobs, and add to scheduler
		var shouldAddToScheduler bool
		for id, storedJob := range storedJobs {
			runtime, ok := runtimeJobs[id]
			if ok {
				// job is found in etcd and worker, we call it "running" job
				if shouldAddToScheduler, err = c.processRunningJob(ctx, runtime, storedJob); err != nil {
					break
				}
				if shouldAddToScheduler {
					scheduler.Add(storedJob)
				}
			} else {
				// job is found in etcd, but not found on any instance, we call it "incoming" job
				if shouldAddToScheduler, err = c.processIncomingJob(ctx, storedJob); err != nil {
					break
				}
				if shouldAddToScheduler {
					scheduler.Add(storedJob)
				}
			}
			delete(runtimeJobs, id)
		}
		if err != nil {
			continue
		}

		// 6. process dangling jobs,
		// a job is dangling when it is running on some worker, but not found in etcd;
		// all jobs left in runtimeJobs now are dangling jobs, we can stop them safely
		if err = c.stopDanglingJobs(ctx, runtimeJobs); err != nil {
			continue
		}

		// 7. generate the schedule plan
		needGlobalRescheduling, plans := scheduler.Schedule()
		if needGlobalRescheduling {
			forceGlobalRescheduling = true
			// stop all runtime jobs, including jobs on coordinator
			if err = c.stopAllRuntimeJobs(ctx, instances); err != nil {
				time.Sleep(time.Second)
				continue
			}
		}

		// 8. scheduling all jobs according to the plans
		if err = c.applySchedulePlans(ctx, plans); err != nil {
			continue
		}
		forceGlobalRescheduling = false

		// 9. wait for the next round,
		// keep blocking until instance/job events happen or already wait for ConfigSchedulerInspectionInterval seconds
		schedulerInspectionInterval := c.configInformer.GetIntConfig(ConfigSchedulerInspectionInterval)
		watchCtx, cancelWatch = context.WithCancel(ctx)
		instanceEvents = c.etcd.Watch(watchCtx, c.path.Instances(), v3.WithPrefix())
		jobEvents = c.etcd.Watch(watchCtx, c.path.Jobs(), v3.WithPrefix())
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(schedulerInspectionInterval) * time.Second):
		case wr := <-instanceEvents:
			if wr.Err() != nil {
				log.Errorf("error watch instance events, err:%v", wr.Err())
				err = wr.Err()
				continue
			}
		case wr := <-jobEvents:
			if wr.Err() != nil {
				log.Errorf("error watch job events, err:%v", wr.Err())
				err = wr.Err()
				continue
			}
		}
	}
}

// queryInstances returns all instances and workers queried from etcd
// instances = workers + coordinator
func (c *Coordinator) queryInstances(ctx context.Context) (instances, workers []*InstanceEntity, err error) {
	defer func() {
		if err != nil {
			log.Errorf("error query all instances and workers, err:%v", err)
		}
	}()

	var gr *v3.GetResponse
	if gr, err = c.etcd.Get(ctx, c.path.Instances(), v3.WithPrefix()); err != nil {
		return nil, nil, err
	}
	coordinatorId := c.CoordinatorId()
	for _, kv := range gr.Kvs {
		var instance InstanceEntity
		if err = json.Unmarshal(kv.Value, &instance); err != nil {
			log.Errorf("error deserialize instance, key:%s, error:%v", kv.Key, err)
			return nil, nil, errors.Errorf("deserialize instance error, key:%s", kv.Key)
		}
		if instance.Id != coordinatorId {
			workers = append(workers, &instance)
		}
		instances = append(instances, &instance)
	}
	return instances, workers, nil
}

func (c *Coordinator) queryJobs(ctx context.Context) (jobs map[string]*JobEntity, err error) {
	defer func() {
		if err != nil {
			log.Errorf("error query all jobs, err:%v", err)
		}
	}()
	var gr *v3.GetResponse
	if gr, err = c.etcd.Get(ctx, c.path.Jobs(), v3.WithPrefix()); err != nil {
		return nil, err
	}
	jobs = make(map[string]*JobEntity)
	for _, kv := range gr.Kvs {
		var job JobEntity
		if err = json.Unmarshal(kv.Value, &job); err != nil {
			log.Errorf("error deserialize job, key:%s, error:%v", kv.Key, err)
			return nil, errors.Errorf("deserialize job error, key:%s", kv.Key)
		}
		job.Revision = kv.ModRevision
		jobs[job.Id] = &job
	}
	return jobs, nil
}

func (c *Coordinator) collectRuntimeJobs(ctx context.Context, instances []*InstanceEntity) (jobs map[string]*JobEntity, err error) {
	defer func() {
		if err != nil {
			log.Errorf("error collect all jobs, err:%v", err)
		}
	}()

	type rpcResponse struct {
		instanceId string
		response   *api.ListWorkerJobsResponse
		err        error
	}

	var (
		rpcChannel chan rpcResponse
		rpcContext context.Context
		rpcCancel  context.CancelFunc
	)

	rpcChannel = make(chan rpcResponse, len(instances))
	rpcContext, rpcCancel = c.buildRpcContext(ctx)
	defer rpcCancel()
	// note: we should also send rpc to myself, because current instance may run some jobs
	// before it is promoted to coordinator
	// we will send rpc requests to all instances concurrently, if any instance returns error, cancel all requests ASAP
	for i := range instances {
		go func(instance *InstanceEntity) {
			req := api.ListWorkerJobsRequest{
				SourceInstanceId: c.instanceId,
				TargetInstanceId: instance.Id,
			}
			if response, err := c.clientProxy.ListWorkerJobs(rpcContext, &req); err != nil {
				rpcChannel <- rpcResponse{instanceId: instance.Id, err: err}
				// some error happens, cancel rpc ctx immediately so other ongoing rpc requests can be canceled too
				rpcCancel()
			} else {
				rpcChannel <- rpcResponse{instanceId: instance.Id, response: response, err: err}
			}
		}(instances[i])
	}

	jobs = make(map[string]*JobEntity)
	for i := 0; i < len(instances); i++ {
		rr := <-rpcChannel
		if rr.err != nil {
			return nil, rr.err
		}
		for _, wj := range rr.response.Jobs {
			job := JobEntity{
				Id:               wj.Id,
				Name:             wj.Name,
				Status:           int(wj.Status),
				StatusUpdateTime: wj.Time.AsTime().UnixMilli(),
				// note: instance id is not instances[i].Id, we only expect #instances rpc responses,
				// there's no any guarantee for their orders, so we must use instanceId from rpcResponse
				Schedule: JobSchedule{Instance: rr.instanceId},
				Message:  wj.Msg,
			}
			jobs[job.Id] = &job
		}
	}
	return
}

func (c *Coordinator) processIncomingJob(ctx context.Context, job *JobEntity) (shouldAddToScheduler bool, err error) {
	defer func() {
		if err != nil {
			log.Errorf("error process incoming job, err:%v", err)
		}
	}()
	switch gpss.JobStatus(job.Status) {
	case gpss.JobStatusPending:
		return true, nil
	case gpss.JobStatusRunning:
		// job is running now
		// if a running job is "incoming", this may be caused by worker crashed.
		// we should change its status back to pending, so it can be scheduled again,
		// we must check its lease to guarantee the job is not running by two workers simultaneously
		return c.tryPendSafely(ctx, job)
	default:
		// we only care about pending/running jobs
		return false, nil
	}
}

func (c *Coordinator) tryPendSafely(ctx context.Context, job *JobEntity) (bool, error) {
	var (
		gr  *v3.GetResponse
		err error
	)
	if gr, err = c.etcd.Get(ctx, c.path.JobLease(job.Id)); err != nil {
		log.Errorf("error query job lease of job%s, err: %v", job, err)
		return false, err
	}
	if len(gr.Kvs) > 0 {
		// job lease still exists, maybe some unreachable instance is still running the job, so we can't pend it safely
		// we must wait job lease expired
		log.Infof("can't pend job%s safely, job lease still exists", job)
		return false, nil
	}
	job.SetStatus(gpss.JobStatusPending)
	// clear schedule instance
	job.Schedule.Instance = ""
	return c.updateJobToStorage(ctx, job)
}

func (c *Coordinator) stopDanglingJobs(ctx context.Context, jobs map[string]*JobEntity) (err error) {
	defer func() {
		if err != nil {
			log.Errorf("error process dangling jobs, err:%v", err)
		}
	}()
	for _, job := range jobs {
		if err = c.stopRuntimeJob(ctx, job); err != nil {
			return err
		}
	}
	return nil
}

func (c *Coordinator) stopRuntimeJob(ctx context.Context, job *JobEntity) (err error) {
	log.Infof("stop runtime job%s on worker:%s", job, job.Schedule.Instance)
	defer func() {
		if err != nil {
			log.Errorf("error stop runtime job, err:%v", err)
		}
	}()
	req := api.RemoveWorkerJobRequest{
		JobId:            job.Id,
		SourceInstanceId: c.instanceId,
		TargetInstanceId: job.Schedule.Instance,
	}
	_, err = c.clientProxy.RemoveWorkerJob(ctx, &req)
	return err
}

func (c *Coordinator) processRunningJob(ctx context.Context, runtime, stored *JobEntity) (shouldAddToScheduler bool, err error) {
	var (
		runEvents     = [2]JobEvent{JobEventRunSuccess, JobEventRunError}
		runtimeStatus = gpss.JobStatus(runtime.Status)
		storedStatus  = gpss.JobStatus(stored.Status)
	)
	log.Infof("process running job%s, runtime:%s, stored:%s", stored, runtimeStatus, storedStatus)
	// firstly we can check if job can transfer from running to success/error, this means job is finished
	for _, event := range runEvents {
		if next, _ := Transfer(storedStatus, event); next == runtimeStatus {
			log.Infof("update job %s from %s to %s", stored, storedStatus, runtimeStatus)
			stored.Status = runtime.Status
			stored.StatusUpdateTime = runtime.StatusUpdateTime
			stored.Message = runtime.Message

			var updated bool
			if updated, err = c.updateJobToStorage(ctx, stored); err != nil {
				return false, err
			}
			if updated {
				// we can remove the job from the worker now
				err = c.stopRuntimeJob(ctx, runtime)
				// job is finished, so we don't need to add it to scheduler again
				return false, err
			}
			// if not updated, maybe job is modified by user concurrently, we can just skip this job and wait next loop
			log.Infof("job% is not updated, skip and wait next loop", stored)
			return false, nil
		}
	}

	// job is still running, we should check whether to pend it again
	if runtimeStatus == gpss.JobStatusRunning && storedStatus == gpss.JobStatusRunning {
		if c.shouldPendAgain(runtime, stored) {
			if err = c.stopRuntimeJob(ctx, runtime); err != nil {
				return false, err
			}
			return c.tryPendSafely(ctx, stored)
		}
		return true, nil
	}

	// status can't be transferred, the job shouldn't be running in coordinator's perspective, but it's running,
	// maybe user updates job via gpsscli, then we should stop it and wait next loop
	if storedStatus != gpss.JobStatusRunning {
		err = c.stopRuntimeJob(ctx, runtime)
		return false, err
	}

	// we reach an unexpected status, print a warn log here to help find what happened
	log.Warnf("[cluster event] unexpected job status detected, runtime:%s, stored:%s", runtimeStatus, storedStatus)
	return false, nil
}

func (c *Coordinator) shouldPendAgain(runtime, stored *JobEntity) bool {
	// running on an unexpected instance
	if runtime.Schedule.Instance != stored.Schedule.Instance {
		log.Infof("job %s is running on unexpected instance, current:%s, expected:%s, pend it",
			runtime, runtime.Schedule.Instance, stored.Schedule.Instance)
		return true
	}
	// job is running on coordinator, this may happen when a worker is promoted to coordinator,
	// coordinator is not allowed to run jobs, so we should pend it and wait scheduler schedule it to a worker
	if runtime.Schedule.Instance == c.CoordinatorId() {
		log.Infof("job %s is running on coordinator %s, pend it", runtime, runtime.Schedule.Instance)
		return true
	}
	return false
}

func (c *Coordinator) stopAllRuntimeJobs(ctx context.Context, instances []*InstanceEntity) (err error) {
	defer func() {
		if err != nil {
			log.Errorf("error stop all runtime jobs, err:%v", err)
		}
	}()

	var (
		rpcChannel chan error
		rpcContext context.Context
		rpcCancel  context.CancelFunc
	)

	rpcChannel = make(chan error, len(instances))
	rpcContext, rpcCancel = c.buildRpcContext(ctx)
	defer rpcCancel()
	for i := range instances {
		go func(instance *InstanceEntity) {
			log.Infof("stop all runtime jobs on instance %s", instance)
			req := &api.RemoveWorkerJobsRequest{
				SourceInstanceId: c.instanceId,
				TargetInstanceId: instance.Id,
			}
			if _, err := c.clientProxy.RemoveWorkerJobs(rpcContext, req); err != nil {
				rpcChannel <- err
				rpcCancel()
			} else {
				rpcChannel <- err
			}
		}(instances[i])
	}
	for i := 0; i < len(instances); i++ {
		if err := <-rpcChannel; err != nil {
			return err
		}
	}
	return nil
}

func (c *Coordinator) applySchedulePlans(ctx context.Context, plans []*JobEntity) (err error) {
	defer func() {
		if err != nil {
			log.Errorf("error apply schedule plans, err:%v", err)
		}
	}()

	var errs []error
	for _, plan := range plans {
		log.Infof("try to apply schedule plan, job %s -> instance [%s]", plan, plan.Schedule.Instance)
		if err = c.startRuntimeJob(ctx, plan); err != nil {
			plan.Message = err.Error()
			_, _ = c.updateJobToStorage(ctx, plan)
			errs = append(errs, err)
			continue
		}
		plan.SetStatus(gpss.JobStatusRunning)
		// consider the case:
		// job is started on a worker, but fail to update status to etcd,
		// this inconsistent case doesn't harm much, because the job will be pended and rescheduled in next round
		if _, err = c.updateJobToStorage(ctx, plan); err != nil {
			return err
		}
		log.Infof("apply schedule plan success")
	}
	if len(plans) > 0 {
		log.Infof("apply schedule plan finished, total:%d, error:%d", len(plans), len(errs))
	}
	return multierr.Combine(errs...)
}

func (c *Coordinator) startRuntimeJob(ctx context.Context, job *JobEntity) (err error) {
	log.Infof("start runtime job%s on worker:%s", job, job.Schedule.Instance)
	defer func() {
		if err != nil {
			log.Errorf("error start runtime job, err:%v", err)
		}
	}()

	if err = c.grantJobLease(ctx, job); err != nil {
		return
	}

	req := api.StartWorkerJobRequest{
		JobId:            job.Id,
		SourceInstanceId: c.instanceId,
		TargetInstanceId: job.Schedule.Instance,
	}
	_, err = c.clientProxy.StartWorkerJob(ctx, &req)
	return err
}

func (c *Coordinator) grantJobLease(ctx context.Context, job *JobEntity) (err error) {
	var (
		getResponse   *v3.GetResponse
		ttl           int
		grantResponse *v3.LeaseGrantResponse
	)

	if getResponse, err = c.etcd.Get(ctx, c.path.JobLease(job.Id)); err != nil {
		log.Errorf("error query job lease of job%s, err: %v", job, err)
		return
	}
	if len(getResponse.Kvs) > 0 {
		log.Infof("can't start job%s, job lease still exists", job)
		return errors.Errorf("can't start job%s, job lease still exists", job)
	}

	ttl = c.configInformer.GetIntConfig(ConfigSchedulerJobLeaseTimeout)
	if grantResponse, err = c.etcd.Grant(ctx, int64(ttl)); err != nil {
		log.Errorf("error grant job lease of job%s, err: %v", job, err)
		return
	}
	log.Infof("grant job lease to instance, job%s, instance:%s, lease:%d, ttl:%ds",
		job, job.Schedule.Instance, grantResponse.ID, ttl)
	_, err = c.etcd.Put(ctx, c.path.JobLease(job.Id), job.Schedule.Instance, v3.WithLease(grantResponse.ID))
	return
}

func (c *Coordinator) updateJobToStorage(ctx context.Context, job *JobEntity) (updated bool, err error) {
	defer func() {
		if err != nil {
			log.Errorf("error update job status to etcd, err:%v", err)
		}
	}()
	var (
		idKey       string
		value       []byte
		transaction *v3.TxnResponse
	)
	idKey = c.path.Job(job.Id)
	if value, err = json.Marshal(job); err != nil {
		return
	}
	if transaction, err = c.etcd.Txn(ctx).
		If(
			v3.Compare(v3.ModRevision(idKey), "=", job.Revision),
		).
		Then(
			v3.OpPut(idKey, string(value)),
		).Commit(); err != nil {
		return false, err
	}
	return transaction.Succeeded, nil
}

// buildRpcContext builds the context for rpc requests between instances,
// the context is the child context of grpc request with timeout ConfigInstanceRpcTimeout seconds,
// because sometimes the rpc may stick, so we need a timeout to prevent blocking periodicInspection
func (c *Coordinator) buildRpcContext(parent context.Context) (context.Context, context.CancelFunc) {
	rpcTimeout := c.configInformer.GetIntConfig(ConfigInstanceRpcTimeout)
	return context.WithTimeout(parent, time.Duration(rpcTimeout*int(time.Second)))
}

func NewCoordinator(instanceId string, path Path, configInformer *ConfigInformer, etcd *v3.Client, clientProxy *ClientProxy) *Coordinator {
	return &Coordinator{
		instanceId:     instanceId,
		path:           path,
		configInformer: configInformer,
		etcd:           etcd,
		clientProxy:    clientProxy,
	}
}
