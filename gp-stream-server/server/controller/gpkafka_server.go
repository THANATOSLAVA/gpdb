package controller

import (
	"fmt"

	"context"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/parse"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/golang/protobuf/ptypes"
	"github.com/pkg/errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	errPasswordIsEmpty       = errors.New("password is empty")
	errHashInShadowIsEmpty   = errors.New("hash string in shadow is empty")
	errRawYamlContentIsEmpty = errors.New("raw yaml content is empty")
)

// GpkafkaServer serves the gpkafka RPC call
type GpkafkaServer struct {
	jobManager    *JobManager
	jobStore      gpss.JobStoreService
	flowManager   flow.FlowManager
	conf          *common.Config
	intelligencer gpss.IntelligenceService
}

// NewGpkafkaServer return a gpkafka server.
func NewGpkafkaServer(conf *common.Config,
	intelligencer gpss.IntelligenceService,
	jc gpss.JobCollectService,
	jobStore gpss.JobStoreService) *GpkafkaServer {

	v, str := kafka.LibraryVersion()
	gpss.Glogger.Infof("librdkafka version: %s(%x)", str, v)
	server := &GpkafkaServer{
		jobStore:      jobStore,
		conf:          conf,
		intelligencer: intelligencer,
	}
	jobManager := NewJobManager(jc, server.onJobStatusChange)
	server.jobManager = jobManager
	return server
}

// SubmitRawJob submits a job by config.yaml content
// enable config V1/V2 and new style config
func (s *GpkafkaServer) SubmitRawJob(ctx context.Context, request *jobapi.SubmitRawJobRequest) (resp *jobapi.SubmitJobResponse, err error) {
	defer func() {
		if nil == err {
			gpss.Glogger.Infof("submit successfully, job name %v", request.JobName)
			return
		}
		err = util.ErrWrapf(err, "SubmitRawJob failed")
	}()
	content := request.GetYamlContent()
	if 0 == len(content) {
		return nil, errRawYamlContentIsEmpty
	}
	config, err := parse.OmniParseToJobConfig([]byte(content))
	if err != nil {
		return
	}
	resp, err = s.SubmitJobByConfig(ctx, config, request.GetJobName())
	if err == nil && resp != nil {
		param := &gpss.JobStoreAddRequest{
			ID:         resp.JobId,
			Name:       request.JobName,
			YmlContent: []byte(request.YamlContent),
		}
		if e := s.jobStore.Add(ctx, param); e != nil {
			gpss.Glogger.Errorf("failed to store new job '%s'\n%v", resp.JobId, e)
		}
	}
	return
}

func (s *GpkafkaServer) checkAndReset(jobConfig *jobconfig.JobConfig) (err error) {
	defer func() { err = util.ErrWrapf(err, "checkAndReset failed") }()
	dbconf, err := jobConfig.GetDBConf()
	if err != nil {
		return
	}
	err = s.resetDBPasswordIfShadowed(dbconf)
	return
}

// SubmitJob submit a job by request and return JobID
func (s *GpkafkaServer) SubmitJob(ctx context.Context, request *jobapi.SubmitJobRequest) (resp *jobapi.SubmitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "SubmitJob failed") }()
	config, err := common.SubmitJobRequest2JobConfig(request)
	if err != nil {
		return
	}
	name := common.GetJobNameFromPb(request)
	resp, err = s.SubmitJobByConfig(ctx, config, name)
	return
}

// SubmitJobByConfig submit a job by kafka/file config directly
// there are also some config in SubmitJobRequest
func (s *GpkafkaServer) SubmitJobByConfig(ctx context.Context, conf *jobconfig.JobConfig, jobName string) (resp *jobapi.SubmitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "SubmitJobByConfig failed") }()
	err = s.checkAndReset(conf)
	if nil != err {
		return
	}
	// Acquire write lock for job list
	s.jobManager.rw.Lock()
	defer s.jobManager.rw.Unlock()
	var jobID string
	//jobName := request.GetOption().GetName()
	jobID, err = s.genJobID(conf)
	if nil != err {
		return
	}
	if jobName == "" {
		jobName = jobID
	}

	resp = &jobapi.SubmitJobResponse{}
	/*FIXME: Is it safe to replace job here? As the job is either referenced by a
	  running job in the backend or by gpkafka_server to operate the job.
	  As for SubmitJobByConfig 、StartJob and StopJob, those api calls all get a jobManager lock,
	  so only one can be executed. So if a job is not running, it's ok to replace it as there are no
	  other goroutines are using it?
	*/
	updateConfig, conflictJobName, err := s.processConflictJob(jobID, jobName)
	if err != nil {
		return
	}

	if updateConfig {
		resp.Message = fmt.Sprintf("found job %v, and its configuration is updated successfully", conflictJobName)
	}
	if conflictJobName != "" {
		stoppedJobMsg := fmt.Sprintf("stopped job %v with same unique job ID", conflictJobName)
		if resp.Message != "" {
			resp.Message += ", " + stoppedJobMsg
		} else {
			resp.Message = stoppedJobMsg
		}
	}

	var j job.Job
	var confSchedule *shared.ConfigSchedule
	//TODO: Should update the job config instead of creating a job
	if conf.Kafka != nil {
		jobOption := &kafkaload.JobOption{
			Config:       conf.Kafka,
			ServerConfig: s.conf,
			Fm:           s.flowManager,
			Name:         jobName,
		}
		kj, err1 := kafkaload.NewJob(jobOption)
		if err1 != nil {
			err = err1
			return
		}
		confSchedule = kj.GetSchedule()
		j = kj
	} else if conf.File != nil {
		fj, err2 := fileload.NewFileJob(conf.File, s.conf, s.flowManager, jobName)
		if err2 != nil {
			err = err2
			return
		}
		confSchedule = fj.GetSchedule()
		j = fj
	}

	if nil == j {
		err = errors.Errorf("build job instance failed. jobName=%s", jobName)
		return
	}

	var schedule *job.Schedule
	if confSchedule != nil {
		schedule = &job.Schedule{
			Retries:       confSchedule.MaxRetries,
			RetryInterval: confSchedule.GetRetryInterval(),
		}
	}

	resp.JobName = j.GetName()
	resp.JobId = j.GetUniqueKey()
	if success := s.jobManager.PutJob(j, schedule); !success {
		err = errors.Errorf("A job named %s already exists.", jobName)
	}

	return
}

func (s *GpkafkaServer) processConflictJob(jobID string, jobName string) (updateConfig bool, conflictJobName string, err error) {
	existedJobDesc, ok := s.jobManager.GetJobDescByID(jobID)

	//config is not conflicted with other jobs or conflict job name
	// is different from the job name. Check if the name is conflicted with others, if the
	//name is conflicted, report error
	if !ok || existedJobDesc.jb.GetName() != jobName {
		_, ok1 := s.jobManager.GetJobDescByName(jobName)
		if ok1 {
			err = errors.Errorf("A same named job %s already exists", jobName)
			return
		}
	}
	//config and name both not conflict with others
	if !ok {
		return
	}

	existedJobDesc.Lock()
	defer existedJobDesc.Unlock()

	/*config is conflicted with other jobs
	  1) if the conflict job is not running, delete it directly
	  2) if the conflict job is running, return the job name
	*/
	conflictJobID := existedJobDesc.jb.GetUniqueKey()
	conflictJobName = existedJobDesc.jb.GetName()
	if existedJobDesc.status.Code == job.JobRunning {
		err = errors.Errorf("A job named %s with same config is already running, %s", conflictJobName, common.FormatConflictingJobErr(conflictJobID))
		return
	}
	//if the existing job is not running, delete the existing job
	s.jobManager.DeleteJob(existedJobDesc.jb)
	updateConfig = true
	return
}

// RemoveJob removes a job from job server. The job must not be in running state.
func (s *GpkafkaServer) RemoveJob(ctx context.Context, req *jobapi.RemoveJobRequest) (*jobapi.RemoveJobResponse, error) {
	// Acquire write lock for job list
	s.jobManager.rw.Lock()
	defer s.jobManager.rw.Unlock()
	successJobCollection := make([]*jobapi.JobResponse, 0, 1)
	failedJobCollection := make([]*jobapi.JobResponse, 0, 1)
	resp := &jobapi.RemoveJobResponse{
		SuccessJobs: successJobCollection,
		FailedJobs:  failedJobCollection,
	}
	jobResponse := &jobapi.JobResponse{
		JobId:   req.JobIdentifier.GetJobId(),
		JobName: req.JobIdentifier.GetJobName(),
	}
	desc, ok := s.getJobDescByIdentifier(req.JobIdentifier)
	if !ok {
		jobResponse.FailedReason = "Job can not be found"
		resp.FailedJobs = append(resp.FailedJobs, jobResponse)
	} else {
		err := s.removeOneJob(ctx, desc)
		if err != nil {
			jobResponse.FailedReason = err.Error()
			resp.FailedJobs = append(resp.FailedJobs, jobResponse)
		} else {
			resp.SuccessJobs = append(resp.SuccessJobs, jobResponse)
		}
	}
	return resp, nil
}

// RemoveAllJobs removes all jobs execpt the running jobs.
func (s *GpkafkaServer) RemoveAllJobs(ctx context.Context, req *jobapi.RemoveAllJobRequest) (*jobapi.RemoveJobResponse, error) {
	// Acquire write lock for job list
	s.jobManager.rw.Lock()
	defer s.jobManager.rw.Unlock()
	successJobCollection := make([]*jobapi.JobResponse, 0, len(s.jobManager.jobs))
	failedJobCollection := make([]*jobapi.JobResponse, 0, len(s.jobManager.jobs))
	resp := &jobapi.RemoveJobResponse{
		SuccessJobs: successJobCollection,
		FailedJobs:  failedJobCollection,
	}
	for _, desc := range s.jobManager.jobs {
		id := desc.jb.GetUniqueKey()
		jobResponse := &jobapi.JobResponse{
			JobId:   id,
			JobName: desc.jb.GetName(),
		}
		err := s.removeOneJob(ctx, desc)
		if err != nil {
			jobResponse.FailedReason = err.Error()
			resp.FailedJobs = append(resp.FailedJobs, jobResponse)
		} else {
			resp.SuccessJobs = append(resp.SuccessJobs, jobResponse)
		}
	}
	return resp, nil

}

func (s *GpkafkaServer) removeOneJob(ctx context.Context, desc *JobDesc) error {
	id := desc.jb.GetUniqueKey()
	desc.Lock()
	defer desc.Unlock()
	// check if current job is running
	if desc.status.Code == job.JobRunning {
		return errors.New("Job is still running")
	}
	s.jobManager.DeleteJob(desc.jb)
	_, e := s.jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{IDs: []string{id}})
	// if jobStore.Remove fails, we just log the error. The job deletion is still success
	if e != nil {
		gpss.Glogger.Errorf("Failed to remove job '%s' from store. Error: %v", id, e)
	}
	return nil
}

// ListJobs list jobs's information.
func (s *GpkafkaServer) ListJobs(ctx context.Context, request *jobapi.ListJobRequest) (resp *jobapi.ListJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "ListJobs failed") }()
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	defer s.jobManager.rw.RUnlock()

	resp = &jobapi.ListJobResponse{}
	var info job.Info
	// if request.JobIdentifiers is nil or the JobIdentifiers is empty, it means listing all jobs
	if request.JobIdentifiers == nil {
		for _, desc := range s.jobManager.jobs {
			if info, err = desc.jb.GetInfo(); nil != err {
				return nil, err
			}
			info.PB.Status, err = desc.status.PB()
			if err != nil {
				return nil, err
			}
			resp.JobInfos = append(resp.JobInfos, info.GetPB())
		}
	} else {
		for _, jobIdentifier := range request.JobIdentifiers {
			desc, ok := s.getJobDescByIdentifier(jobIdentifier)
			if !ok {
				continue
			}
			if info, err = desc.jb.GetInfo(); nil != err {
				return nil, err
			}
			info.PB.Status, err = desc.status.PB()
			if err != nil {
				return nil, err
			}
			resp.JobInfos = append(resp.JobInfos, info.GetPB())
		}
	}
	return resp, nil
}

// GetJobConfig gets job config
// TODO:this method is not implemented yet! Please finish it when possible
func (s *GpkafkaServer) GetJobConfig(ctx context.Context, req *jobapi.GetJobConfigRequest) (*jobapi.GetJobConfigResponse, error) {
	return &jobapi.GetJobConfigResponse{}, nil
}

func (s *GpkafkaServer) getInitJobOptions(j job.Job, request *jobapi.StartJobRequest) (opts interface{}, err error) {
	switch j.(type) {
	case *kafkaload.KafkaJob:
		options := &kafkaload.JobInitOptions{
			QuitAtEOF: common.GetQeofFromStartRequest(request),
		}
		options.OffsetType, options.OffsetValue, err = common.GetOffsetFromStartRequest(request)
		if nil != err {
			return
		}
		opts = options
	case *fileload.FileJob:
	}
	return
}

// StartJob starts a job
func (s *GpkafkaServer) StartJob(ctx context.Context, request *jobapi.StartJobRequest) (startJobResponse *jobapi.StartJobResponse, err error) {
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	defer s.jobManager.rw.RUnlock()

	desc, ok := s.getJobDescByIdentifier(request.JobIdentifier)
	if !ok {
		gpss.Glogger.Errorf("Job can not be found %v", request.JobIdentifier)
		return &jobapi.StartJobResponse{
			FailedJobs: []*jobapi.JobResponse{
				{
					FailedReason: "Job can not be found",
				},
			},
		}, errors.New("Job can not be found")
	}

	desc.Lock()
	defer desc.Unlock()
	if desc.status.Code == job.JobRunning {
		return &jobapi.StartJobResponse{
			FailedJobs: []*jobapi.JobResponse{
				{
					JobId:        desc.jb.GetUniqueKey(),
					JobName:      desc.jb.GetName(),
					FailedReason: fmt.Sprintf("The job %s is running.", desc.jb.GetName()),
				},
			},
		}, errors.Errorf("The job %s is running.", desc.jb.GetName())
	}

	opts, err := s.getInitJobOptions(desc.jb, request)
	if err != nil {
		return &jobapi.StartJobResponse{
			FailedJobs: []*jobapi.JobResponse{
				{
					JobId:        desc.jb.GetUniqueKey(),
					JobName:      desc.jb.GetName(),
					FailedReason: err.Error(),
				},
			},
		}, err
	}

	err = s.jobManager.RunJob(desc, opts)
	if err != nil {
		return &jobapi.StartJobResponse{
			FailedJobs: []*jobapi.JobResponse{
				{
					JobId:        desc.jb.GetUniqueKey(),
					JobName:      desc.jb.GetName(),
					FailedReason: err.Error(),
				},
			},
		}, err
	}

	return &jobapi.StartJobResponse{
		SuccessJobs: []*jobapi.JobResponse{
			{
				JobId:   desc.jb.GetUniqueKey(),
				JobName: desc.jb.GetName(),
			},
		},
	}, nil
}

func safeStartJobByJobDesc(desc *JobDesc, jobManager *JobManager, initJobOption interface{}) error {
	desc.Lock()
	defer desc.Unlock()

	if desc.status.Code == job.JobRunning {
		return nil
	}

	// Caller need to lock and unlock jobManager.Guard()
	return jobManager.RunJob(desc, initJobOption)
}

func (s *GpkafkaServer) StartAllJobs(ctx context.Context, request *jobapi.StartAllJobRequest) (*jobapi.StartJobResponse, error) {
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	defer s.jobManager.rw.RUnlock()

	successJobs := make([]*jobapi.JobResponse, 0)
	failedJobs := make([]*jobapi.JobResponse, 0)

	for _, desc := range s.jobManager.jobs {
		oneJobRequest := &jobapi.StartJobRequest{
			ExtraOption: request.ExtraOption,
		}

		initJobOption, err := s.getInitJobOptions(desc.jb, oneJobRequest)
		if err != nil {
			failedJobs = append(failedJobs, &jobapi.JobResponse{
				JobId:        desc.jb.GetUniqueKey(),
				JobName:      desc.jb.GetName(),
				FailedReason: err.Error(),
			})
			continue
		}

		err = safeStartJobByJobDesc(desc, s.jobManager, initJobOption)
		if err != nil {
			failedJobs = append(failedJobs, &jobapi.JobResponse{
				JobId:        desc.jb.GetUniqueKey(),
				JobName:      desc.jb.GetName(),
				FailedReason: err.Error(),
			})
		} else {
			successJobs = append(successJobs, &jobapi.JobResponse{
				JobId:   desc.jb.GetUniqueKey(),
				JobName: desc.jb.GetName(),
			})
		}
	}

	return &jobapi.StartJobResponse{
		SuccessJobs: successJobs,
		FailedJobs:  failedJobs,
	}, nil

}

// StopJob stops a job.
// It will return response with failed reason if the job's status is not stopped.
func (s *GpkafkaServer) StopJob(ctx context.Context, request *jobapi.StopJobRequest) (rsp *jobapi.StopJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "StopJob rpc failed") }()
	successJobCollection := make([]*jobapi.JobResponse, 0)
	failedJobCollection := make([]*jobapi.JobResponse, 0)
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	gpss.Glogger.Debugf("Stop job %v", request.JobIdentifier)
	desc, ok := s.getJobDescByIdentifier(request.JobIdentifier)
	if !ok {
		s.jobManager.rw.RUnlock()
		gpss.Glogger.Debugf("Job can not be found %v", request.JobIdentifier)
		resp := &jobapi.JobResponse{
			JobId:        request.JobIdentifier.GetJobId(),
			JobName:      request.JobIdentifier.GetJobName(),
			FailedReason: fmt.Sprintln("Job can not be found"),
		}
		failedJobCollection = append(failedJobCollection, resp)
		return &jobapi.StopJobResponse{
			FailedJobs: failedJobCollection,
		}, nil
	}

	c := desc.Stop(job.JobStopImmediately)
	// release read lock before reading channel
	s.jobManager.rw.RUnlock()
	st := <-c
	resp := &jobapi.JobResponse{
		JobId:   desc.jb.GetUniqueKey(),
		JobName: desc.jb.GetName(),
	}
	if st.Code != job.JobStopped {
		resp.FailedReason = fmt.Sprintf("stop failed, msg: %s", st.ErrMsg)
		failedJobCollection = append(failedJobCollection, resp)
	} else {
		successJobCollection = append(successJobCollection, resp)
	}

	return &jobapi.StopJobResponse{
		SuccessJobs: successJobCollection,
		FailedJobs:  failedJobCollection,
	}, nil
}

type stopJobInfo struct {
	statusCh chan job.Status
	jobID    string
	jobName  string
}

// StopAllJobs stops all jobs.
// It will return an error if the job's status is not stopped.
func (s *GpkafkaServer) StopAllJobs(ctx context.Context, request *jobapi.StopAllJobRequest) (rsp *jobapi.StopJobResponse, err error) {
	var stReceivers []stopJobInfo
	successJobCollection := make([]*jobapi.JobResponse, 0)
	failedJobCollection := make([]*jobapi.JobResponse, 0)

	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	gpss.Glogger.Debug("Stop all jobs")
	for _, desc := range s.jobManager.jobs {
		c := desc.Stop(job.JobStopImmediately)
		stopInfo := stopJobInfo{
			statusCh: c,
			jobID:    desc.jb.GetUniqueKey(),
			jobName:  desc.jb.GetName(),
		}
		stReceivers = append(stReceivers, stopInfo)
	}
	// release read lock before reading channel
	s.jobManager.rw.RUnlock()

	for _, stInfo := range stReceivers {
		st := <-stInfo.statusCh
		resp := &jobapi.JobResponse{
			JobId:   stInfo.jobID,
			JobName: stInfo.jobName,
		}
		if st.Code != job.JobStopped {
			resp.FailedReason = fmt.Sprintf("%s, failed reason: %s\n", stInfo.jobName, st.ErrMsg)
			failedJobCollection = append(failedJobCollection, resp)
		} else {
			successJobCollection = append(successJobCollection, resp)
		}
	}

	return &jobapi.StopJobResponse{
		SuccessJobs: successJobCollection,
		FailedJobs:  failedJobCollection,
	}, nil
}

// WaitJob waits a job to stop.
func (s *GpkafkaServer) WaitJob(ctx context.Context, req *jobapi.WaitJobRequest) (*jobapi.WaitJobResponse, error) {
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	desc, ok := s.getJobDescByIdentifier(req.JobIdentifier)
	s.jobManager.rw.RUnlock()
	if !ok {
		return &jobapi.WaitJobResponse{}, status.Error(codes.NotFound, "Job not found")
	}

	st := desc.Wait()
	return &jobapi.WaitJobResponse{
		Status: &jobapi.JobStatus{
			Code: jobapi.JobStatusCode(st.Code),
			Msg:  st.ErrMsg},
	}, nil
}

// GetJobStatus gets the status of the job
func (s *GpkafkaServer) GetJobStatus(ctx context.Context, req *jobapi.GetJobStatusRequest) (*jobapi.GetJobStatusResponse, error) {
	// Acquire read lock for job list
	s.jobManager.rw.RLock()
	defer s.jobManager.rw.RUnlock()

	desc, ok := s.getJobDescByIdentifier(req.JobIdentifier)
	if !ok {
		return &jobapi.GetJobStatusResponse{}, status.Error(codes.NotFound, "Job not found")
	}
	desc.Lock()
	defer desc.Unlock()

	var jobStatus jobapi.JobStatus
	jobStatus.Code = jobapi.JobStatusCode(desc.status.Code)
	jobStatus.Msg = desc.status.ErrMsg
	jobStatus.Time, _ = ptypes.TimestampProto(desc.status.ChangeTime)
	return &jobapi.GetJobStatusResponse{Status: &jobStatus}, nil
}

// GetJobPartitionStatus is only used in e2e tests, to get current offset of a kafka partition.
func (s *GpkafkaServer) GetJobPartitionStatus(ctx context.Context, req *jobapi.GetJobPartitionStatusRequest) (*jobapi.GetJobPartitionStatusResponse, error) {
	s.jobManager.rw.RLock()
	defer s.jobManager.rw.RUnlock()

	desc, ok := s.jobManager.GetJobDescByName(req.JobId)
	if !ok {
		return &jobapi.GetJobPartitionStatusResponse{}, status.Error(codes.NotFound, "Job not found")
	}
	j := desc.jb
	kj := j.(*kafkaload.KafkaJob)
	if req.PartitionId < 0 {
		return &jobapi.GetJobPartitionStatusResponse{}, status.Error(codes.NotFound, "Partition ID is invalid")
	}
	for i := 0; i < len(kj.Reader.Workers); i++ {
		if req.PartitionId == kj.Reader.Workers[i].GetPartitonID() {
			offset, eof := kj.Reader.Workers[i].GetOffsetInfo()
			resp := &jobapi.GetJobPartitionStatusResponse{
				Offset: offset,
				Eof:    eof,
			}
			return resp, nil
		}
	}

	return &jobapi.GetJobPartitionStatusResponse{}, status.Error(codes.NotFound, "Partition not found")
}

// GetProgressStream return a stream channel for progress
func (s *GpkafkaServer) GetProgressStream(ctx context.Context, req *jobapi.GetCurrentProgressRequest) (<-chan *kafkaload.BatchProgress, error) {
	g := s.jobManager.rw.RLocker()
	g.Lock()
	desc, ok := s.getJobDescByIdentifier(req.JobIdentifier)
	g.Unlock()
	if !ok {
		return nil, status.Error(codes.NotFound, "Job not found")
	}
	j := desc.jb
	kj, ok := j.(*kafkaload.KafkaJob)

	// Only Kafka job has progress feature.
	if ok {
		stream, err := kj.Subscribe(ctx)
		return stream, err
	}
	// Return an empty channel for other job type,
	// it will be closed when job is stopped.
	var stream = make(chan *kafkaload.BatchProgress)
	go func() {
		desc.Wait()
		close(stream)
	}()
	return stream, nil
}

// KafkaloadBatchProgress2APIJobPregress converts kafka BatchProgress to RPC response
func KafkaloadBatchProgress2APIJobPregress(bp *kafkaload.BatchProgress) (*jobapi.GetCurrentProgressResponse, error) {
	progress := &jobapi.GetCurrentProgressResponse{
		InsertedRecordNum: bp.InsertedRows,
		RejectedRecordNum: bp.RejectedRows,
	}
	for _, p := range bp.Partitions {
		startTime, err := ptypes.TimestampProto(p.StartTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get start time invalid")
		}

		endTime, err := ptypes.TimestampProto(p.EndTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get end time invalid")
		}
		progress.PartitionRecords = append(progress.PartitionRecords,
			&jobapi.JobProgressRecord{
				Record: &jobapi.JobHistoryRecord{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: p.BeginOffset,
					EndOffset:   p.EndOffset,
					PartitionId: p.PartitionID},
				MsgSize: p.MsgSize,
				MsgNum:  p.MsgCount})
	}
	return progress, nil
}

// GetCurrentProgress implements the RPC steaming call progress
func (s *GpkafkaServer) GetCurrentProgress(req *jobapi.GetCurrentProgressRequest, server jobapi.JobService_GetCurrentProgressServer) error {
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

// genJobID return an ID by input name, if name is empty, use kafka conf key as the id
func (s *GpkafkaServer) genJobID(conf *jobconfig.JobConfig) (id string, err error) {
	id = conf.GetConfigKey()
	if id == "" {
		return id, errors.New("invalid config")
	}
	return id, nil
}

func (s *GpkafkaServer) resetDBPasswordIfShadowed(dbconf *shared.GreenplumConnection) (err error) {
	if !dbconf.IsPasswordShadowed() {
		return
	}
	var pwd, newPwd string
	if pwd = dbconf.GetPassword(); len(pwd) == 0 {
		err = errHashInShadowIsEmpty
		return
	}
	key := s.conf.GetShadowKey()
	kt := gpss.NewKeyText(key, pwd)
	ctx := context.Background()
	newPwd, err = s.unshadow(ctx, kt)
	if err != nil {
		err = util.ErrWrap(err, "fail to unshadow password")
		return
	}
	dbconf.SetPassword(newPwd)
	return
}

// shadow shadows the password using key.
func (s *GpkafkaServer) shadow(ctx context.Context, kt *gpss.KeyText) (hash string, err error) {
	if 0 == len(kt.GetText()) {
		err = errPasswordIsEmpty
		return
	}
	hash, err = s.intelligencer.Encrypt(ctx, kt)
	return
}

// unshadow decrypts the password using key.
func (s *GpkafkaServer) unshadow(ctx context.Context, kt *gpss.KeyText) (password string, err error) {
	if 0 == len(kt.GetText()) {
		err = errHashInShadowIsEmpty
		return
	}
	password, err = s.intelligencer.Decrypt(ctx, kt)
	return
}

func (s *GpkafkaServer) getJobDescByIdentifier(jobIdentifier *jobapi.JobIdentifier) (*JobDesc, bool) {
	if jobIdentifier.GetJobName() != "" {
		return s.jobManager.GetJobDescByName(jobIdentifier.GetJobName())
	}
	return s.jobManager.GetJobDescByID(jobIdentifier.GetJobId())
}

// Resume resumes all stored jobs. It is supposed to be called before gpss starts serving.
// Errors won't stop the resuming process. Instead, it continues to resume the next job in the store.
func (s *GpkafkaServer) resume(ctx context.Context) {
	result, err := s.jobStore.List(ctx)
	if err != nil {
		gpss.Glogger.Errorf("Failed to list stored jobs. %v", err)
		return
	}
	if len(result.Entities) == 0 {
		gpss.Glogger.Info("'JobStore' has not been configured. No job will be resumed.")
	} else {
		gpss.Glogger.Info("Start resuming jobs...")
	}
	for _, entity := range result.Entities {
		var started bool
		var submitResp *jobapi.SubmitJobResponse
		if len(entity.YmlContent) == 0 {
			gpss.Glogger.Errorf("Failed to resume job '%s': invalid config.", entity.ID)
			continue
		}
		req := &jobapi.SubmitRawJobRequest{
			YamlContent: string(entity.YmlContent),
			JobName:     entity.Name,
		}
		submitResp, err := s.SubmitRawJob(ctx, req)
		if err != nil {
			gpss.Glogger.Errorf("Failed to submit stored job '%s', %v", entity.ID, err)
			continue
		}
		statusCode := entity.StatusCode
		if statusCode != job.JobStopped && statusCode != job.JobUnspecified {
			desc, _ := s.jobManager.GetJobDescByID(entity.ID)
			err = s.jobManager.RunJob(desc, nil)
			if err != nil {
				gpss.Glogger.Errorf("Failed to start stored job '%s', %v.", entity.ID, err)
				// Don't break the loop. The status needs to be printed below
			} else {
				started = true
			}
		}

		if started {
			gpss.Glogger.Infof("Job '%s'('%s') has been submitted and started.", submitResp.JobId, submitResp.JobName)
		} else {
			gpss.Glogger.Infof("Job '%s'('%s') has been submitted.", submitResp.JobId, submitResp.JobName)
		}
	}
	gpss.Glogger.Infof("Finished resuming jobs.")
}

func (s *GpkafkaServer) onJobStatusChange(jobId string, status *job.Status) {
	if err := s.jobStore.SetStatus(context.Background(), &gpss.JobStoreSetStatusRequest{
		ID:   jobId,
		Code: status.Code,
	}); err != nil {
		gpss.Glogger.Errorf("Failed to store job status change for '%s'. Error: %v", jobId, err)
	}
}
