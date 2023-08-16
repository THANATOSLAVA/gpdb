package cluster

import (
	"context"
	"encoding/json"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/manager"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
	recipe "go.etcd.io/etcd/client/v3/experimental/recipes"
	"time"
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
	in := job.GetInfo()
	id := in.ID

	for i := 0; i < maxRetries; i++ {
		old, revision, err := jm.queryById(ctx, id)
		if err != nil && !errors.Is(err, manager.ErrJobNotFound) {
			return "", err
		}

		updated := &JobEntity{Id: id, Name: in.Name, Type: int(in.Type), Content: string(in.Yaml),
			Status: int(gpss.JobStatusSubmitted), StatusUpdateTime: time.Now().UnixMilli()}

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
					response.Job = job.ToSimpleJob()
					response.SD = gpss.StatusDesc{Status: gpss.JobStatusRemoved, UpdatedAt: time.Now()}
					return response, nil
				}
				var job JobEntity
				err = json.Unmarshal(event.Kv.Value, &job)
				if err != nil {
					log.Errorf("error deserialize job, id:%s, error:%v", id, err)
					return response, errors.Errorf("deserialize job error, id:%s", id)
				}
				if !job.IsRunningOrPending() {
					return gpss.ListResponse{Job: job.ToSimpleJob(), SD: job.ToStatusDesc()}, nil
				}
			}
		}
	}
	return gpss.ListResponse{Job: job.ToSimpleJob(), SD: job.ToStatusDesc()}, nil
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
	return gpss.ListResponse{Job: job.ToSimpleJob(), SD: job.ToStatusDesc()}, err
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
			responses = append(responses, gpss.ListResponse{Job: job.ToSimpleJob(), SD: job.ToStatusDesc()})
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

// ensureId always returns the jobId
// if jobNameOrID is jobId, return it directly
// otherwise if jobNameOrID is jobName, query the jobId according to jobName and returns jobId
func (jm *Manager) ensureId(ctx context.Context, jobNameOrID string) (string, error) {
	id, ok, err := jm.queryIdByName(ctx, jobNameOrID)
	if err != nil {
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
	result, err := jm.etcd.Get(ctx, jm.path.Job(jobId))
	if err != nil {
		return nil, 0, err
	}
	if result.Count == 0 {
		return nil, 0, manager.ErrJobNotFound
	}

	var job JobEntity
	err = json.Unmarshal(result.Kvs[0].Value, &job)
	if err != nil {
		log.Errorf("error deserialize job, id:%s, error:%v", jobId, err)
		return nil, 0, errors.Errorf("deserialize job error, id:%s", jobId)
	}
	return &job, result.Kvs[0].ModRevision, nil
}

// queryAll queries all jobs
func (jm *Manager) queryAll(ctx context.Context) (jobs []*JobEntity, err error) {
	defer func() {
		if err != nil {
			log.Infof("query all jobs, count:%d", len(jobs))
		}
	}()
	key := jm.path.Jobs()
	opts := []v3.OpOption{v3.WithLimit(pageSize), v3.WithRange(v3.GetPrefixRangeEnd(key))}
	var result *v3.GetResponse
	for {
		result, err = jm.etcd.Get(ctx, key, opts...)
		if err != nil {
			return nil, err
		}
		for _, kv := range result.Kvs {
			var job JobEntity
			err = json.Unmarshal(kv.Value, &job)
			if err != nil {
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
	idKey := jm.path.Job(job.Id)
	nameKey := jm.path.JobName(job.Name)
	value, err := json.Marshal(job)
	if err != nil {
		return false, err
	}
	var transaction *v3.TxnResponse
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
	idKey := jm.path.Job(job.Id)
	nameKey := jm.path.JobName(job.Name)
	value, err := json.Marshal(job)
	if err != nil {
		return false, err
	}

	var transaction *v3.TxnResponse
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
	idKey := jm.path.Job(job.Id)
	nameKey := jm.path.JobName(job.Name)
	var transaction *v3.TxnResponse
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

// NewManager creates a Manager instance.
func NewManager(instance *Instance) *Manager {
	m := &Manager{
		etcd: instance.Etcd,
		path: instance.Path,
	}
	return m
}
