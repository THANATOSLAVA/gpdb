package manager

import (
	"context"
	"errors"
	"sync"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/listener"
)

var _ ManageInterface = (*Manager)(nil)

// errors
var (
	ErrJobNotFound          = errors.New("job not found in job manager")
	ErrJobIsRunning         = errors.New("job is running")
	ErrJobIsNotRunning      = errors.New("job is not running")
	errJobIsNotStopped      = errors.New("job is not Stopped")
	ErrJobNameExists        = errors.New("a job with same name already exists")
	ErrJobWithSameIDRunning = errors.New("a job with same id is running")
)

// Interface is used mock manager easily.
// TODO: discuss about where should it be.
// It seems too heavy to put this interface in gpss root dir.
type ManageInterface interface {
	// single operation
	Upsert(ctx context.Context, job gpss.Job) (oldJobName string, err error)
	Start(ctx context.Context, jobNameOrID string, options interface{}) (info gpss.JobInfo, err error)
	Stop(ctx context.Context, jobNameOrID string) (info gpss.JobInfo, err error)
	Wait(ctx context.Context, jobNameOrID string) (resp gpss.ListResponse, err error)
	List(ctx context.Context, jobNameOrID string) (resp gpss.ListResponse, err error)
	Delete(ctx context.Context, jobNameOrID string) (info gpss.JobInfo, err error)

	// batch operations
	StartAll(ctx context.Context) (batchResp gpss.BatchOperationResponse)
	StopAll(ctx context.Context) (batchResp gpss.BatchOperationResponse)
	DeleteAll(ctx context.Context) (batchResp gpss.BatchOperationResponse)
	ListBatch(ctx context.Context, jobNameOrIDList ...string) (respList []gpss.ListResponse, err error)

	// Watch returns snapshot of all jobs and a delta channel to transfer change events since snapshot
	Watch(ctx context.Context) (snapshot []gpss.ListResponse, delta <-chan WatchResponse, err error)
}

type WatchResponse struct {
	Event event.StatusEvent
	Err   error
}

// Manager manages the gpss job.
// All job's operations should be handled by Manager including:
// Add, Delete, Start, Stop, Wait.
// Manager will emit JobStatusEvent if necessary.
type Manager struct {
	mu             *sync.Mutex
	jobNames       map[string]string //jobName to jobID map, jobName is alias of jobID
	jobs           map[string]*jobDesc
	jobRunContexts map[string]context.Context

	notifier *listener.Notifier
}
type managerOption func(*Manager)

func WithNotifier(notifier *listener.Notifier) managerOption {
	return func(manager *Manager) {
		manager.notifier = notifier
	}
}

// NewManager creates a Manager instance.
func NewManager(options ...managerOption) (*Manager, error) {
	m := &Manager{
		mu:             &sync.Mutex{},
		jobs:           make(map[string]*jobDesc),
		jobNames:       make(map[string]string),
		jobRunContexts: make(map[string]context.Context),
	}
	for _, option := range options {
		option(m)
	}
	gpss.AddShutdownHook(func() {
		gpss.Glogger.Infof("server is shutting down, try to stop all running jobs...")
		m.StopAll(context.Background())
		gpss.Glogger.Infof("all running jobs stopped")
	})
	return m, nil
}

func (m *Manager) ManagerPrepare() {
	go func() {
		for {
			select {
			case retryJobID := <-listener.RetryChannel:
				m.retry(retryJobID)
			case jobItem := <-listener.TimeupChannel:
				if jobItem.Action == "stop" {
					desc, err := m.getDesc(jobItem.JobID)
					if nil != err {
						return
					}
					desc.timerInfo.SetAutoStopFlag(true)
					if _, err := m.Stop(context.Background(), jobItem.JobID); nil == err {
						gpss.Glogger.Infof("Schedule: stop by schedule successfully, job id no is: %s ", jobItem.JobID)
						eInfo := event.EmitEventInfo{
							Caller:    "Manager.ManagerPrepare",
							Name:      desc.getName(),
							Id:        jobItem.JobID,
							From:      gpss.JobStatusRunning,
							To:        gpss.JobStatusSuccess,
							Msg:       "stop by schedule successfully",
							JobYaml:   desc.getYaml(),
							Summary:   desc.getExecSummary(),
							RetryInfo: desc.retryInfo,
							TimerInfo: desc.timerInfo,
							Alert:     desc.alert,
						}
						emitEvent(eInfo)
					} else {
						gpss.Glogger.Debugf("Schedule: failed to stop by schedule, job id no is: %s ", jobItem.JobID)
					}
					desc.timerInfo.SetAutoStopFlag(false)
				} else if jobItem.Action == "start" {
					if _, err := m.Start(context.Background(), jobItem.JobID, jobItem.Options); nil == err {
						gpss.Glogger.Infof("Schedule: start by schedule successfully, job id no is: %s ", jobItem.JobID)
						desc, err := m.getDesc(jobItem.JobID)
						if nil != err {
							return
						}
						eInfo := event.EmitEventInfo{
							Caller:    "Manager.ManagerPrepare",
							Name:      desc.getName(),
							Id:        jobItem.JobID,
							From:      gpss.JobStatusStopped,
							To:        gpss.JobStatusRunning,
							Msg:       "restart by schedule successfully",
							JobYaml:   desc.getYaml(),
							Summary:   desc.getExecSummary(),
							RetryInfo: desc.retryInfo,
							TimerInfo: desc.timerInfo,
							Alert:     desc.alert,
						}
						emitEvent(eInfo)
					} else {
						gpss.Glogger.Debugf("Schedule: failed to start by schedule, job id no is: %s ", jobItem.JobID)
					}
				}
			}
		}
	}()
}

// each job will have a job name(default is same as jobID)
func (m *Manager) getIDbyName(jobName string) (jobID string, ok bool) {
	jobID, ok = m.jobNames[jobName]
	return
}

func (m *Manager) getDesc(jobNameOrID string) (desc *jobDesc, err error) {
	var id string
	var ok bool
	if id, ok = m.getIDbyName(jobNameOrID); !ok {
		id = jobNameOrID
	}
	desc, ok = m.jobs[id]
	if !ok {
		err = ErrJobNotFound
	}
	return
}

// Upsert updates or inserts a job into Manager.
// if job is updated successfully, oldJobName will be returned.
// 1) Insert
// insert a job, if the job's id and name all do not exist in Manager,
// then a job inserted.
//
// 2) Update
// The job ID already exists.
// The exist job will be updated if meet the following requirements:
//
//	  1 the exist job's status is not running
//	  2 if the new job name != the exist job name, then there shouldn't be
//	    another job with the same name fo new job.
//
//			ex2.1: insert a Job{Name: xmen, ID: 001}
//			There is already a job: Job{Name: supermen, ID: 001}.
//			Then the Upsert will succeed and the exist job will be updated.
//
//			ex2.2: insert a Job{Name: xmen, ID: 001}
//			There are already 2 jobs: Job{Name: supermen, ID: 001} and Job{Name: xmen, ID 002}.
//			Then the Upsert failed because there is already a job with the name xmen.
//
// if an old job is replaced, oldJobName is returned
func (m *Manager) Upsert(_ context.Context, job gpss.Job) (oldJobName string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	desc, err := newJobDesc(job, m.mu)
	if nil != err {
		return
	}
	id := desc.getID()
	existDesc, ok := m.jobs[id]
	if !ok {
		// insert a new job
		err = m.insert(desc)
		return
	}
	// replace old job
	return m.update(existDesc, desc)
}

func (m *Manager) insert(desc *jobDesc) (err error) {
	id, name := desc.getID(), desc.getName()
	if _, ok := m.jobNames[name]; ok {
		// check the name exists, a job with same name already exists.
		return ErrJobNameExists
	}
	// insert directly
	m.jobs[id] = desc
	m.jobNames[name] = id
	desc.setStatusSubmitted()
	eInfo := event.EmitEventInfo{
		Caller:    "Manager.insert",
		Name:      name,
		Id:        id,
		From:      gpss.JobStatusUnspecified,
		To:        gpss.JobStatusSubmitted,
		Msg:       "insert a job",
		JobYaml:   desc.getYaml(),
		Summary:   desc.getExecSummary(),
		RetryInfo: desc.retryInfo,
		TimerInfo: desc.timerInfo,
		Alert:     desc.alert,
	}
	emitEvent(eInfo)
	return nil
}

func (m *Manager) update(oldDesc, newDesc *jobDesc) (oldJobName string, err error) {
	// replace oldDesc with newDesc
	oldJobName = oldDesc.getName()
	if oldDesc.isRunning() {
		// job is running, can't be replaced
		err = ErrJobWithSameIDRunning
		return
	}
	id, name := newDesc.getID(), newDesc.getName()
	if oldJobName != name {
		// need to check name exists
		if _, ok := m.jobNames[name]; ok {
			// check the name exists, a job with same name already exists.
			err = ErrJobNameExists
			return
		}
	}
	delete(m.jobNames, oldJobName)
	m.jobNames[name] = id
	m.jobs[id] = newDesc
	newDesc.setStatusSubmitted()
	// replace using the existDesc status
	eInfo := event.EmitEventInfo{
		Caller:    "Manager.update",
		Name:      name,
		Id:        id,
		From:      oldDesc.getStatus(),
		To:        gpss.JobStatusSubmitted,
		Msg:       event.MsgReplace,
		JobYaml:   newDesc.getYaml(),
		Summary:   newDesc.getExecSummary(),
		RetryInfo: newDesc.retryInfo,
		TimerInfo: newDesc.timerInfo,
		Alert:     newDesc.alert,
	}
	emitEvent(eInfo)
	return
}

// Start start a job, if no error returned, it means the job has been started .
// If job is running, an error will be returned.
// if start failed, there won't be an error event.
// if failed to start when retry, an error event will be emitted.
// reset the job retry schedule.
func (m *Manager) Start(ctx context.Context, jobNameOrID string, options interface{}) (jobInfo gpss.JobInfo, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.start(ctx, jobNameOrID, options, true)
}

func (m *Manager) start(ctx context.Context, jobNameOrID string, options interface{}, initRetryInfo bool) (jobInfo gpss.JobInfo, err error) {
	var desc *jobDesc
	if desc, err = m.getDesc(jobNameOrID); err != nil {
		return
	}
	if desc.isRunning() {
		err = ErrJobIsRunning
		return
	}
	if initRetryInfo {
		desc.initRetry(desc.job.GetInfo())
	}
	return m.startByDesc(ctx, desc, options)
}

func (m *Manager) startByDesc(ctx context.Context, desc *jobDesc, options interface{}) (jobInfo gpss.JobInfo, err error) {
	if err = m.prepare(ctx, desc, options); nil != err {
		return
	}
	info := desc.getInfo()

	// we use different context for job.prepare and job.do,
	// context for job.prepare is grpc request's context,
	// context for job.do is gpss.JobInitOptions.RunCtx or context.Background() if not specified
	var runCtx = context.Background()
	if options != nil {
		if j, ok := options.(*gpss.JobInitOptions); ok {
			if j != nil && j.RunCtx != nil {
				runCtx = j.RunCtx
			}
		}
	}
	// record run context in jobRunContexts, because we need to use it again when retrying job
	// there's no need to add a lock here, because we're holding lock now when enter this function
	m.jobRunContexts[info.ID] = runCtx
	go m.do(runCtx, desc)
	return info, nil
}

// StartAll starts all jobs.
func (m *Manager) StartAll(ctx context.Context) (batchResp gpss.BatchOperationResponse) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sList, fList := make([]gpss.OperationResponse, 0), make([]gpss.OperationResponse, 0)
	for _, curDesc := range m.jobs {
		var resp gpss.OperationResponse
		var info gpss.JobInfo
		var err error
		if curDesc.isRunning() {
			// skip the running job
			continue
		}
		if info, err = m.startByDesc(ctx, curDesc, nil); nil != err {
			resp = newOperationResponse(info, err)
			fList = append(fList, resp)
		} else {
			resp = newOperationResponse(info, nil)
			sList = append(sList, resp)
		}
	}
	batchResp = gpss.BatchOperationResponse{
		SuccessList: sList,
		FailList:    fList,
	}
	return
}

// StopAll stops all jobs if possible.
func (m *Manager) StopAll(_ context.Context) (batchResp gpss.BatchOperationResponse) {
	// try to stop all jobs
	// the job can be removed or updated during StopAll process
	// but for a single job, it's concurrency safe to be stopped.

	// find all jobs' id first
	var i int
	m.mu.Lock()
	var ids = make([]string, len(m.jobs))
	for k := range m.jobs {
		ids[i] = k
		i++
	}
	m.mu.Unlock() // need to release here.
	sList, fList := make([]gpss.OperationResponse, 0), make([]gpss.OperationResponse, 0)
	for _, id := range ids {
		var resp gpss.OperationResponse
		var err error
		var info gpss.JobInfo
		if info, err = m.Stop(context.Background(), id); nil != err {
			resp = newOperationResponse(info, err)
			fList = append(fList, resp)
		} else {
			resp = newOperationResponse(info, nil)
			sList = append(sList, resp)
		}
	}
	batchResp = gpss.BatchOperationResponse{
		SuccessList: sList,
		FailList:    fList,
	}
	return
}

// Stop stops a job, if no error returned, it means the job has been stopped.
func (m *Manager) Stop(_ context.Context, jobNameOrID string) (info gpss.JobInfo, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	desc, err := m.getDesc(jobNameOrID)
	if nil != err {
		return
	}
	info = desc.getInfo()
	defer desc.disableRetry() // end the retry
	if !desc.isRunning() {
		err = ErrJobIsNotRunning
		// job is not running
		return
	}
	for desc.isRunning() {
		// wait for job stopped
		// Can cond.Broadcast() before Wait()?
		// No, the doWithoutRetry goroutine can not broadcast until
		// the below Wait() is called and release the lock.
		desc.cancel() // a new desc may be replaced
		desc.cond.Wait()
	}
	if !desc.isStopped() {
		// stop failed, job has error
		err = errJobIsNotStopped
		return
	}
	// stop job successfully
	// if the job is successfully stopped by schedule, rather than user cmd, check and trigger auto-stop-restart
	if desc.timerInfo.AutoStopFlag && desc.timerInfo.AutoStopRestartInterval != time.Duration(0) {
		gpss.Glogger.Debugf("Manager emits a job schedule restart plan to scheduleListener, JobName: %s", desc.getName())
		eInfo := event.EmitEventInfo{
			Caller:    "Manager.Stop",
			Name:      desc.getName(),
			Id:        desc.getID(),
			From:      desc.getStatus(),
			To:        desc.getStatus(),
			Msg:       event.MsgScheduleRestart,
			JobYaml:   desc.getYaml(),
			Summary:   desc.getExecSummary(),
			RetryInfo: desc.retryInfo,
			TimerInfo: desc.timerInfo,
			Alert:     desc.alert,
		}
		emitEvent(eInfo)
	}
	return
}

// Wait until job is not running.
func (m *Manager) Wait(_ context.Context, jobNameOrID string) (resp gpss.ListResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	desc, err := m.getDesc(jobNameOrID)
	if nil != err {
		return
	}
	for desc.isRunning() {
		desc.cond.Wait()
	}
	resp = desc.toListResponse()
	return
}

// Delete deletes a job whose status is not running.
// If the job doesn't exist or status is running, an error is returned.
func (m *Manager) Delete(_ context.Context, jobNameOrID string) (info gpss.JobInfo, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	info, err = m.delete(jobNameOrID)
	return
}

func (m *Manager) delete(jobNameOrID string) (info gpss.JobInfo, err error) {
	desc, err := m.getDesc(jobNameOrID)
	if nil != err {
		return
	}
	info = desc.getInfo()
	if desc.isRunning() {
		err = ErrJobIsRunning
		return
	}
	delete(m.jobNames, desc.getName())
	delete(m.jobs, desc.getID())
	delete(m.jobRunContexts, desc.getID())
	eInfo := event.EmitEventInfo{
		Caller:    "Manager.Delete",
		Name:      desc.getName(),
		Id:        desc.getID(),
		From:      desc.getStatus(),
		To:        gpss.JobStatusRemoved,
		Msg:       "delete a job",
		JobYaml:   desc.getYaml(),
		Summary:   desc.getExecSummary(),
		RetryInfo: desc.retryInfo,
		TimerInfo: desc.timerInfo,
		Alert:     desc.alert,
	}
	emitEvent(eInfo)
	return
}

// DeleteAll deletes all jobs whose status is not running.
func (m *Manager) DeleteAll(_ context.Context) (batchResp gpss.BatchOperationResponse) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sList, fList := make([]gpss.OperationResponse, 0), make([]gpss.OperationResponse, 0)
	for k := range m.jobs {
		var resp gpss.OperationResponse
		var info gpss.JobInfo
		var err error
		if info, err = m.delete(k); nil != err {
			resp = newOperationResponse(info, err)
			fList = append(fList, resp)
		} else {
			resp = newOperationResponse(info, nil)
			sList = append(sList, resp)
		}
	}
	batchResp = gpss.BatchOperationResponse{
		SuccessList: sList,
		FailList:    fList,
	}
	return
}

// ListBatch returns job info and job status.
// if jobNameOrIDList is empty , it will return all jobs.
func (m *Manager) ListBatch(_ context.Context, jobNameOrIDList ...string) (respList []gpss.ListResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	respList = make([]gpss.ListResponse, 0)
	// List all jobs
	if 0 == len(jobNameOrIDList) {
		for _, v := range m.jobs {
			resp := v.toListResponse()
			respList = append(respList, resp)
		}
		return respList, nil
	}

	// List jobs of jobNameOrIDList.
	for _, item := range jobNameOrIDList {
		var resp gpss.ListResponse
		if resp, err = m.list(item); nil != err {
			return
		}
		respList = append(respList, resp)
	}
	return
}

// List a job, for test easily.
func (m *Manager) List(_ context.Context, jobNameOrID string) (resp gpss.ListResponse, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.list(jobNameOrID)
}

// list without lock
func (m *Manager) list(jobNameOrID string) (resp gpss.ListResponse, err error) {
	desc, err := m.getDesc(jobNameOrID)
	if nil != err {
		return
	}
	resp = desc.toListResponse()
	return resp, nil
}

func (m *Manager) Watch(ctx context.Context) ([]gpss.ListResponse, <-chan WatchResponse, error) {
	var (
		jobs  []gpss.ListResponse
		delta chan WatchResponse
		err   error
	)
	if jobs, err = m.ListBatch(ctx); err != nil {
		return nil, nil, err
	}
	delta = make(chan WatchResponse)
	go func() {
		events := m.notifier.Fork()
		defer m.notifier.Unfork(events)
		defer close(delta)
		for {
			select {
			case event := <-events:
				delta <- WatchResponse{Event: event}
			case <-ctx.Done():
				return
			}
		}
	}()
	return jobs, delta, nil
}

func (m *Manager) prepare(ctx context.Context, desc *jobDesc, options interface{}) (err error) {
	originStatus := desc.getStatus()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err = desc.job.Prepare(ctx, options); nil != err {
		// if job failed to start, set status to error
		// and there won't be job retry because job is not running
		desc.setStatusError(err.Error())
		eInfo := event.EmitEventInfo{
			Caller:    "Manager.prepare",
			Name:      desc.getName(),
			Id:        desc.getID(),
			From:      originStatus,
			To:        gpss.JobStatusError,
			Msg:       "prepare a job but error happens",
			JobYaml:   desc.getYaml(),
			Summary:   desc.getExecSummary(),
			RetryInfo: desc.retryInfo,
			TimerInfo: desc.timerInfo,
			Alert:     desc.alert,
		}
		emitEvent(eInfo)
		return err // we need desc to retry
	}
	desc.readyForCancel = make(chan struct{})
	desc.setStatusRunning()
	eInfo := event.EmitEventInfo{
		Caller:    "Manager.prepare",
		Name:      desc.getName(),
		Id:        desc.getID(),
		From:      originStatus,
		To:        gpss.JobStatusRunning,
		Msg:       "prepare and start a job",
		JobYaml:   desc.getYaml(),
		Summary:   desc.getExecSummary(),
		RetryInfo: desc.retryInfo,
		TimerInfo: desc.timerInfo,
		Alert:     desc.alert,
	}
	emitEvent(eInfo)
	return nil
}

func (m *Manager) do(ctx context.Context, desc *jobDesc) {
	if err := m.doWithoutRetry(ctx, desc); nil != err {
		gpss.Glogger.Errorf("start job %s failed, %v", desc.getName(), err)
	}
}

// Can this func be called concurrently?
// No, before this func, prepare will be called.
// The job status will be changed here.
// If status is still running, it can not reach here.
func (m *Manager) doWithoutRetry(ctx context.Context, desc *jobDesc) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	desc.cancelFunc = cancel
	close(desc.readyForCancel)
	if desc.timerInfo.RunningDuration != time.Duration(0) {
		gpss.Glogger.Debugf("Manager emits a job schedule plan to scheduleListener, JobName: %s", desc.getName())
		eInfo := event.EmitEventInfo{
			Caller:    "Manager.doWithoutRetry",
			Name:      desc.getName(),
			Id:        desc.getID(),
			From:      desc.getStatus(),
			To:        desc.getStatus(),
			Msg:       event.MsgScheduleStop,
			JobYaml:   desc.getYaml(),
			Summary:   desc.getExecSummary(),
			RetryInfo: desc.retryInfo,
			TimerInfo: desc.timerInfo,
			Alert:     desc.alert,
		}
		emitEvent(eInfo)
	}
	jobErr := desc.job.Do(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	// update used retry times
	jobInfo := desc.job.GetInfo()
	if jobInfo.NeedResetRetryTimes {
		desc.reset()
	}
	eInfo := event.EmitEventInfo{
		Caller:    "Manager.do",
		Name:      desc.getName(),
		Id:        desc.getID(),
		JobYaml:   desc.getYaml(),
		Summary:   desc.getExecSummary(),
		RetryInfo: desc.retryInfo,
		TimerInfo: desc.timerInfo,
		Alert:     desc.alert,
	}
	if nil != jobErr {
		err = jobErr
		if errors.Is(err, gpss.ErrStoppedByUser) {
			desc.setStatusStopped()
			eInfo.From = gpss.JobStatusRunning
			eInfo.To = gpss.JobStatusStopped
			eInfo.Msg = "stop by user or schedule"
			emitEvent(eInfo)
		} else {
			desc.setStatusError(jobErr.Error())
			eInfo.From = gpss.JobStatusRunning
			eInfo.To = gpss.JobStatusError
			eInfo.Msg = jobErr.Error()
			emitEvent(eInfo)
		}
	} else {
		desc.setStatusSuccess()
		eInfo.From = gpss.JobStatusRunning
		eInfo.To = gpss.JobStatusSuccess
		eInfo.Msg = "job finish successfully"
		emitEvent(eInfo)
	}
	desc.cond.Broadcast() // tell wait processes
	return err
}

// retry a job.
// increase times
// try to start the job
func (m *Manager) retry(jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	desc, err := m.getDesc(jobID)
	if err != nil {
		gpss.Glogger.Warnf("retry job doesn't exist anymore, jobID: %s", jobID)
		return
	}
	if !m.retryCheck(desc) {
		return
	}

	var opts *gpss.JobInitOptions
	if runCtx, ok := m.jobRunContexts[jobID]; ok {
		opts = &gpss.JobInitOptions{
			RunCtx: runCtx,
		}
	}
	// retry will ignore options except run context
	if _, err = m.start(context.Background(), desc.getID(), opts, false); err != nil {
		gpss.Glogger.Errorf("retry job %s failed, %v", desc.getName(), err)
	}
}

func (m *Manager) retryCheck(desc *jobDesc) bool {
	id, name := desc.getID(), desc.getName()
	currentDesc, _ := m.getDesc(id)
	if currentDesc != desc {
		gpss.Glogger.Warnf("retry job %s has been replaced, stop old schedule", name)
		return false
	}
	if desc.isRunning() {
		gpss.Glogger.Warnf("retry job %s has been started during retry interval, stop schedule", name)
		return false
	}
	return true
}

func emitEvent(eInfo event.EmitEventInfo) {
	e := event.StatusEvent{
		JobName:           eInfo.Name,
		JobID:             eInfo.Id,
		From:              eInfo.From,
		To:                eInfo.To,
		Message:           eInfo.Msg,
		JobYaml:           eInfo.JobYaml,
		TotalAffectedRows: eInfo.Summary.TotalAffectedRows,
		TotalRejectedRows: eInfo.Summary.TotalRejectedRows,
		JobRetryInfo:      eInfo.RetryInfo,
		JobTimerInfo:      eInfo.TimerInfo,
		JobAlert:          eInfo.Alert,
	}
	if err := event.EmitStatusEvent(e); nil != err {
		gpss.Glogger.Warnf("%v emit event: %v failed: %v", eInfo.Caller, e.Str(), err)
	}
}

func newOperationResponse(info gpss.JobInfo, err error) gpss.OperationResponse {
	resp := &gpss.OperationResponse{
		Info: info,
	}
	if nil != err {
		resp.ErrMsg = err.Error()
	}
	return *resp
}
