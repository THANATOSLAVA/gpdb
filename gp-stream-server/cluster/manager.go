package cluster

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/manager"
	"github.com/pivotal/gp-stream-server/server/loader/jobs"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
	recipe "go.etcd.io/etcd/client/v3/experimental/recipes"
)

var _ manager.ManageInterface = (*Manager)(nil)

const (
	maxRetries = 5
	pageSize   = 200
)

var errExceedMaxRetries = errors.New("concurrent failure exceeds max retry times")

// Manager manages the gpss job.
// All job's operations should be handled by Manager including:
// Add, Delete, Start, Stop, Wait.
type Manager struct {
	etcd *v3.Client
	path Path
}

func (jm *Manager) Upsert(ctx context.Context, job gpss.Job) (oldJobName string, err error) {
	var (
		in   = job.GetInfo()
		id   = in.ID
		load int
	)

	if load, err = jobs.EstimateLoad(job); err != nil {
		return "", err
	}

	for i := 0; i < maxRetries; i++ {
		old, revision, err := jm.queryById(ctx, id)
		if err != nil && !errors.Is(err, manager.ErrJobNotFound) {
			return "", err
		}

		updated := &JobEntity{Id: id, Name: in.Name, Type: int(in.Type), Content: string(in.Yaml),
			Schedule: JobSchedule{Load: load},
			Status:   int(gpss.JobStatusSubmitted), StatusUpdateTime: time.Now().UnixMilli()}

		if old == nil {
			if shouldRetry, err := jm.insertIfAbsent(ctx, updated); err != nil || !shouldRetry {
				return "", err
			}
			continue
		}
		if old.IsRunningOrPending() {
			return "", manager.ErrJobWithSameIDRunning
		}

		if shouldRetry, err := jm.updateWithRevision(ctx, updated, revision, old.Name); err != nil || !shouldRetry {
			return old.Name, err
		}
	}
	return "", errExceedMaxRetries
}

func (jm *Manager) Start(ctx context.Context, jobNameOrID string, options interface{}) (in gpss.JobInfo, err error) {
	log.Infof("start job:%s", jobNameOrID)
	defer func() {
		if err == nil {
			log.Infof("start job:%s success", jobNameOrID)
		} else {
			log.Errorf("error start job:%s, err:%v", jobNameOrID, err)
		}
	}()
	id, err := jm.ensureId(ctx, jobNameOrID)
	if err != nil {
		return in, err
	}

	var opts *gpss.JobInitOptions
	if options == nil {
		opts = &gpss.JobInitOptions{}
	} else {
		opts = options.(*gpss.JobInitOptions)
	}
	for i := 0; i < maxRetries; i++ {
		job, revision, err := jm.queryById(ctx, id)
		if err != nil {
			return in, err
		}

		if next, err := Transfer(gpss.JobStatus(job.Status), JobEventUserStart); err != nil {
			return in, err
		} else {
			job.Status = int(next)
		}

		job.StartTime = time.Now().UnixMilli()
		if opts.QuitAtEOF {
			job.Options.QuitAtEOF = true
		}
		if opts.SkipExplain {
			job.Options.SkipExplain = true
		}

		if shouldRetry, err := jm.updateWithRevision(ctx, job, revision); err != nil {
			return in, err
		} else {
			if shouldRetry {
				continue
			}
			return gpss.JobInfo{ID: job.Id, Name: job.Name}, nil
		}
	}
	return in, errExceedMaxRetries
}

func (jm *Manager) Stop(ctx context.Context, jobNameOrID string) (in gpss.JobInfo, err error) {
	log.Infof("stop job:%s", jobNameOrID)
	defer func() {
		if err == nil {
			log.Infof("stop job:%s success", jobNameOrID)
		} else {
			log.Errorf("error stop job:%s, err:%v", jobNameOrID, err)
		}
	}()
	id, err := jm.ensureId(ctx, jobNameOrID)
	if err != nil {
		return in, err
	}
	for i := 0; i < maxRetries; i++ {
		job, revision, err := jm.queryById(ctx, id)
		if err != nil {
			return in, err
		}

		if next, err := Transfer(gpss.JobStatus(job.Status), JobEventUserStop); err != nil {
			return in, err
		} else {
			job.Status = int(next)
		}

		if shouldRetry, err := jm.updateWithRevision(ctx, job, revision); err != nil {
			return in, err
		} else {
			if shouldRetry {
				continue
			}
			return gpss.JobInfo{ID: job.Id, Name: job.Name}, nil
		}
	}
	return in, errExceedMaxRetries
}

func (jm *Manager) Wait(ctx context.Context, jobNameOrID string) (response gpss.ListResponse, err error) {
	log.Infof("wait job:%s", jobNameOrID)
	defer func() {
		if err == nil {
			log.Infof("wait job:%s finished, status:%v", jobNameOrID, response.SD.Status)
		} else {
			log.Errorf("error wait job:%s, err:%v", jobNameOrID, err)
		}
	}()
	id, err := jm.ensureId(ctx, jobNameOrID)
	if err != nil {
		return response, err
	}
	job, revision, err := jm.queryById(ctx, id)
	if err != nil {
		return response, err
	}
	if job.IsRunningOrPending() {
		// ensure watch is canceled when rpc ctx is done
		watchCtx, cancelWatch := context.WithCancel(ctx)
		// ensure watch is canceled anyway
		defer cancelWatch()
		ch := jm.etcd.Watch(watchCtx, jm.path.Job(job.Id), v3.WithRev(revision+1))
		if ch == nil {
			return response, recipe.ErrNoWatcher
		}
		for wr := range ch {
			if wr.Err() != nil {
				log.Errorf("error wait job:%s, err:%v", id)
				return response, wr.Err()
			}
			for _, event := range wr.Events {
				if event.Type == v3.EventTypeDelete {
					job.Status = int(gpss.JobStatusRemoved)
					job.StatusUpdateTime = time.Now().UnixMilli()
					response, err = jm.parseToListResponse(job)
					return response, nil
				}
				var job JobEntity
				err = json.Unmarshal(event.Kv.Value, &job)
				if err != nil {
					log.Errorf("error deserialize job, id:%s, error:%v", id, err)
					return response, errors.Errorf("deserialize job error, id:%s", id)
				}
				if !job.IsRunningOrPending() {
					return jm.parseToListResponse(&job)
				}
			}
		}
	}
	return jm.parseToListResponse(job)
}

func (jm *Manager) List(ctx context.Context, jobNameOrID string) (resp gpss.ListResponse, err error) {
	id, err := jm.ensureId(ctx, jobNameOrID)
	if err != nil {
		return resp, err
	}
	job, _, err := jm.queryById(ctx, id)
	if err != nil {
		return resp, err
	}
	return jm.parseToListResponse(job)
}

func (jm *Manager) Delete(ctx context.Context, jobNameOrID string) (in gpss.JobInfo, err error) {
	log.Infof("delete job:%s", jobNameOrID)
	defer func() {
		if err == nil {
			log.Infof("delete job:%s success", jobNameOrID)
		} else {
			log.Errorf("error delete job:%s, err:%v", jobNameOrID, err)
		}
	}()
	id, err := jm.ensureId(ctx, jobNameOrID)
	if err != nil {
		return in, err
	}
	for i := 0; i < maxRetries; i++ {
		job, revision, err := jm.queryById(ctx, id)
		if err != nil {
			return in, err
		}

		if _, err := Transfer(gpss.JobStatus(job.Status), JobEventUserRemove); err != nil {
			return in, err
		}

		if shouldRetry, err := jm.removeWithRevision(ctx, job, revision); err != nil {
			return in, err
		} else {
			if shouldRetry {
				continue
			}
			return gpss.JobInfo{ID: job.Id, Name: job.Name}, nil
		}
	}
	return in, errExceedMaxRetries
}

func (jm *Manager) StartAll(ctx context.Context) (batchResponse gpss.BatchOperationResponse) {
	log.Infof("start all jobs")
	defer func() {
		log.Infof("start all jobs finished, success:%d, failure:%d",
			len(batchResponse.SuccessList), len(batchResponse.FailList))
	}()
	var successList, failList []gpss.OperationResponse
	jobs, err := jm.queryAll(ctx)
	if err != nil {
		log.Errorf("error query all jobs from storage, err:%v", err)
		return batchResponse
	}
	for _, job := range jobs {
		// skip the running job
		if job.IsRunningOrPending() {
			continue
		}

		if in, err := jm.Start(ctx, job.Id, nil); err != nil {
			failList = append(failList, gpss.OperationResponse{Info: in, ErrMsg: err.Error()})
		} else {
			successList = append(successList, gpss.OperationResponse{Info: in})
		}
	}
	return gpss.BatchOperationResponse{SuccessList: successList, FailList: failList}
}

func (jm *Manager) StopAll(ctx context.Context) (batchResponse gpss.BatchOperationResponse) {
	log.Infof("stop all jobs")
	defer func() {
		log.Infof("stop all jobs finished, success:%d, failure:%d",
			len(batchResponse.SuccessList), len(batchResponse.FailList))
	}()
	var successList, failList []gpss.OperationResponse
	jobs, err := jm.queryAll(ctx)
	if err != nil {
		log.Errorf("error query all jobs from storage, err:%v", err)
		return batchResponse
	}
	for _, job := range jobs {
		if in, err := jm.Stop(ctx, job.Id); err != nil {
			failList = append(failList, gpss.OperationResponse{Info: in, ErrMsg: err.Error()})
		} else {
			successList = append(successList, gpss.OperationResponse{Info: in})
		}
	}
	return gpss.BatchOperationResponse{SuccessList: successList, FailList: failList}
}

func (jm *Manager) DeleteAll(ctx context.Context) (batchResponse gpss.BatchOperationResponse) {
	log.Infof("delete all jobs")
	defer func() {
		log.Infof("delete all jobs finished, success:%d, failure:%d",
			len(batchResponse.SuccessList), len(batchResponse.FailList))
	}()
	var successList, failList []gpss.OperationResponse
	jobs, err := jm.queryAll(ctx)
	if err != nil {
		log.Errorf("error query all jobs from storage, err:%v", err)
		return batchResponse
	}
	for _, job := range jobs {
		if in, err := jm.Delete(ctx, job.Id); err != nil {
			failList = append(failList, gpss.OperationResponse{Info: in, ErrMsg: err.Error()})
		} else {
			successList = append(successList, gpss.OperationResponse{Info: in})
		}
	}
	return gpss.BatchOperationResponse{SuccessList: successList, FailList: failList}
}

func (jm *Manager) ListBatch(ctx context.Context, jobNameOrIDList ...string) (responses []gpss.ListResponse, err error) {
	// List all jobs
	if 0 == len(jobNameOrIDList) {
		jobs, err := jm.queryAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, job := range jobs {
			if response, err := jm.parseToListResponse(job); err != nil {
				return nil, err
			} else {
				responses = append(responses, response)
			}
		}
		return responses, nil
	}
	for _, item := range jobNameOrIDList {
		var response gpss.ListResponse
		if response, err = jm.List(ctx, item); err != nil {
			return
		}
		responses = append(responses, response)
	}
	return
}

func (jm *Manager) Watch(ctx context.Context) (snapshot []gpss.ListResponse, delta <-chan manager.WatchResponse, err error) {

	if snapshot, err = jm.ListBatch(ctx); err != nil {
		return nil, nil, err
	}

	deltaChan := make(chan manager.WatchResponse, 256) // Buffered channel

	//Start etcd watch
	go func() {
		defer close(deltaChan)

		watchCtx, cancelWatch := context.WithCancel(ctx)
		defer cancelWatch()

		// Get current revision
		getResp, err := jm.etcd.Get(ctx, jm.path.Jobs(), v3.WithPrefix(), v3.WithCountOnly())
		if err != nil {
			select {
			case deltaChan <- manager.WatchResponse{Err: err}:
			case <-ctx.Done():
			}
			return
		}

		// Start watching from the next revision
		ch := jm.etcd.Watch(watchCtx, jm.path.Jobs(),
			v3.WithPrefix(),
			v3.WithRev(getResp.Header.Revision+1))

		for {
			select {
			case <-ctx.Done():
				return
			case wr, ok := <-ch:
				if !ok {
					// Channel closed
					return
				}
				if wr.Err() != nil {
					select {
					case deltaChan <- manager.WatchResponse{Err: wr.Err()}:
					case <-ctx.Done():
					}
					return
				}

				for _, etcdEvent := range wr.Events {
					statusEvent, err := jm.etcdEventToStatusEvent(etcdEvent)
					if err != nil {
						log.Errorf("error converting etcd event to status event: %v", err)
						continue
					}

					select {
					case deltaChan <- manager.WatchResponse{Event: statusEvent}:
					case <-ctx.Done():
						return
					}
				}
			}
		}
	}()

	return snapshot, deltaChan, nil
}

func (jm *Manager) etcdEventToStatusEvent(etcdEvent *v3.Event) (event.StatusEvent, error) {
	var statusEvent event.StatusEvent

	switch etcdEvent.Type {
	case v3.EventTypePut:
		// Job created or updated
		var job JobEntity
		if err := json.Unmarshal(etcdEvent.Kv.Value, &job); err != nil {
			return statusEvent, err
		}

		// Determine if this is create or update by checking previous value
		var prevStatus gpss.JobStatus = gpss.JobStatusUnspecified
		if etcdEvent.PrevKv != nil {
			var prevJob JobEntity
			if err := json.Unmarshal(etcdEvent.PrevKv.Value, &prevJob); err == nil {
				prevStatus = gpss.JobStatus(prevJob.Status)
			}
		}

		statusEvent = event.StatusEvent{
			JobName:           job.Name,
			JobID:             job.Id,
			JobYaml:           []byte(job.Content),
			From:              prevStatus,
			To:                gpss.JobStatus(job.Status),
			Message:           job.Message,
			TotalAffectedRows: -1, // this is not stored in etcd
			TotalRejectedRows: -1, // this is not stored in etcd
		}

	case v3.EventTypeDelete:
		// Job deleted - extract job ID from key
		jobId := jm.extractJobIdFromKey(string(etcdEvent.Kv.Key))
		var jobName string = jobId                            // fallback, we update this later
		var prevStatus gpss.JobStatus = gpss.JobStatusRunning // fallback
		var jobYaml []byte
		if etcdEvent.PrevKv != nil {
			var prevJob JobEntity
			if err := json.Unmarshal(etcdEvent.PrevKv.Value, &prevJob); err == nil {
				jobName = prevJob.Name
				prevStatus = gpss.JobStatus(prevJob.Status)
				jobYaml = []byte(prevJob.Content)
			}
		}

		statusEvent = event.StatusEvent{
			JobName: jobName,
			JobID:   jobId,
			JobYaml: jobYaml,
			From:    prevStatus,
			To:      gpss.JobStatusRemoved,
			Message: "Job deleted from cluster",
		}
	}

	return statusEvent, nil
}

func (jm *Manager) extractJobIdFromKey(key string) string {
	// Key format: /gpss/<cluster-id>/jobs/id/<job-id>
	parts := strings.Split(key, "/")
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return ""
}

// ensureId always returns the jobId
// if jobNameOrID is jobId, return it directly
// otherwise if jobNameOrID is jobName, query the jobId according to jobName and returns jobId
func (jm *Manager) ensureId(ctx context.Context, jobNameOrID string) (string, error) {
	var (
		id  string
		ok  bool
		err error
	)
	if id, ok, err = jm.queryIdByName(ctx, jobNameOrID); err != nil {
		return "", err
	}
	if ok {
		return id, nil
	}
	return jobNameOrID, nil
}

// queryIdByName returns jobId by jobName
func (jm *Manager) queryIdByName(ctx context.Context, jobName string) (string, bool, error) {
	result, err := jm.etcd.Get(ctx, jm.path.JobName(jobName))
	if err != nil || result.Count == 0 {
		return "", false, err
	}
	return string(result.Kvs[0].Value), true, nil
}

// queryById queries the job entity stored in etcd
func (jm *Manager) queryById(ctx context.Context, jobId string) (*JobEntity, int64, error) {
	return queryJobById(ctx, jm.etcd, jm.path, jobId)
}

// queryAll queries all jobs
func (jm *Manager) queryAll(ctx context.Context) (jobs []*JobEntity, err error) {
	defer func() {
		if err != nil {
			log.Infof("query all jobs, count:%d", len(jobs))
		}
	}()
	var (
		key    = jm.path.Jobs()
		opts   = []v3.OpOption{v3.WithLimit(pageSize), v3.WithRange(v3.GetPrefixRangeEnd(key))}
		result *v3.GetResponse
	)
	for {
		if result, err = jm.etcd.Get(ctx, key, opts...); err != nil {
			return nil, err
		}
		for _, kv := range result.Kvs {
			var job JobEntity
			if err = json.Unmarshal(kv.Value, &job); err != nil {
				log.Errorf("error deserialize job, key:%s, error:%v", kv.Key, err)
				return nil, errors.Errorf("deserialize job error, key:%s", kv.Key)
			}
			jobs = append(jobs, &job)
		}
		if !result.More {
			return
		}
		// move to next key
		key = string(append(result.Kvs[len(result.Kvs)-1].Key, 0))
	}
}

// insertIfAbsent tries to insert the job entity in a transaction
// if transaction failed, there may be 2 reasons:
// 1. name already exists, then we just report the error and don't need to retry
// 2. id already exists, then we should try to perform an update instead of an insert
func (jm *Manager) insertIfAbsent(ctx context.Context, job *JobEntity) (shouldRetry bool, err error) {
	var (
		idKey       = jm.path.Job(job.Id)
		nameKey     = jm.path.JobName(job.Name)
		value       []byte
		transaction *v3.TxnResponse
	)
	if value, err = json.Marshal(job); err != nil {
		return false, err
	}
	if transaction, err = jm.etcd.Txn(ctx).
		If(
			v3.Compare(v3.CreateRevision(idKey), "=", 0),
			v3.Compare(v3.CreateRevision(nameKey), "=", 0),
		).
		Then(
			v3.OpPut(idKey, string(value)),
			v3.OpPut(nameKey, job.Id),
		).
		Else( // txn failed, we count nameKey to see if it is caused by name conflicts
			v3.OpGet(nameKey, v3.WithCountOnly()),
		).Commit(); err != nil {
		return false, err
	}
	if transaction.Succeeded {
		log.Debugf("job inserted: %+v", job)
		return false, nil
	}
	// transaction failed
	if transaction.Responses[0].GetResponseRange().Count > 0 {
		// reason 1: name conflicts, no need to retry
		return false, manager.ErrJobNameExists
	}
	// reason 2: concurrent insert, id already exists, we should retry to perform an update instead of insert
	return true, nil
}

// updateWithRevision tries to update the job entity in a transaction
// if oldName is specified and oldName doesn't equal with job.Name, we should update name -> id mapping together
// if transaction failed, there may be 2 reasons:
// 1. name already exists, then we just report the error and don't need to retry
// 2. revision is out of date, then we should retry
func (jm *Manager) updateWithRevision(ctx context.Context, job *JobEntity, revision int64, oldName ...string) (shouldRetry bool, err error) {
	var (
		idKey       = jm.path.Job(job.Id)
		nameKey     = jm.path.JobName(job.Name)
		value       []byte
		transaction *v3.TxnResponse
	)
	if value, err = json.Marshal(job); err != nil {
		return false, err
	}
	if len(oldName) == 0 || oldName[0] == job.Name {
		// update but don't need to rename
		if transaction, err = jm.etcd.Txn(ctx).
			If(
				v3.Compare(v3.ModRevision(idKey), "=", revision),
			).
			Then(
				v3.OpPut(idKey, string(value)),
			).Commit(); err != nil {
			return false, err
		}
		if transaction.Succeeded {
			log.Debugf("job updated: %+v", job)
			return false, nil
		}
		// transaction failed
		return true, nil
	}

	// update and rename
	oldNameKey := jm.path.JobName(oldName[0])
	if transaction, err = jm.etcd.Txn(ctx).
		If(
			v3.Compare(v3.ModRevision(idKey), "=", revision),
			v3.Compare(v3.CreateRevision(nameKey), "=", 0),
		).
		Then(
			v3.OpPut(idKey, string(value)),
			v3.OpPut(nameKey, job.Id),
			v3.OpDelete(oldNameKey),
		).
		Else(
			v3.OpGet(nameKey, v3.WithCountOnly()),
		).Commit(); err != nil {
		return false, err
	}
	if transaction.Succeeded {
		log.Debugf("job updated: %+v", job)
		return false, nil
	}
	// transaction failed
	if transaction.Responses[0].GetResponseRange().Count > 0 {
		// reason 1: name conflicts, no need to retry
		return false, manager.ErrJobNameExists
	}
	// reason 2: concurrent update
	return true, nil
}

// removeWithRevision tries to remove the job entity in a transaction
func (jm *Manager) removeWithRevision(ctx context.Context, job *JobEntity, revision int64) (shouldRetry bool, err error) {
	var (
		idKey       = jm.path.Job(job.Id)
		nameKey     = jm.path.JobName(job.Name)
		transaction *v3.TxnResponse
	)
	if transaction, err = jm.etcd.Txn(ctx).
		If(
			v3.Compare(v3.ModRevision(idKey), "=", revision),
		).
		Then(
			// remove job entity and job name -> job id mapping together
			v3.OpDelete(idKey),
			v3.OpDelete(nameKey),
		).Commit(); err != nil {
		return false, err
	}
	if transaction.Succeeded {
		log.Debugf("job removed: %+v", job)
		return false, nil
	}
	// transaction failed
	return true, nil
}

func (jm *Manager) parseToListResponse(entity *JobEntity) (gpss.ListResponse, error) {
	var (
		job     gpss.Job
		err     error
		status  gpss.JobStatus
		message string
	)
	if job, err = jobs.Create(entity.Name, entity.Content, jobs.WithId(entity.Id)); err != nil {
		return gpss.ListResponse{}, err
	}

	status = gpss.JobStatus(entity.Status)
	message = entity.Message
	if status == gpss.JobStatusRunning {
		// if status is running, we attach the instance id which job is running in message
		message = entity.Schedule.Instance
	}
	return gpss.ListResponse{
		Job: job,
		SD: gpss.StatusDesc{
			Status:    status,
			UpdatedAt: time.UnixMilli(entity.StatusUpdateTime),
			Msg:       message,
		}}, nil
}

// NewManager creates a Manager instance.
func NewManager(etcd *v3.Client, path Path) *Manager {
	m := &Manager{
		etcd: etcd,
		path: path,
	}
	return m
}
