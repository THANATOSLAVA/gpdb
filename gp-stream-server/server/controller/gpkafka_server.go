package controller

import (
	"fmt"
	"strconv"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/kafkaload"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/golang/protobuf/ptypes"
	ptm "github.com/golang/protobuf/ptypes/timestamp"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
	"golang.org/x/net/context"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var (
	errPasswordIsEmpty     = errors.New("password is empty")
	errHashInShadowIsEmpty = errors.New("hash string in shadow is empty")
)

// GpkafkaServer serves the gpkafka RPC call
type GpkafkaServer struct {
	jobManager    *JobManager
	flowManager   flow.FlowManager
	conf          *common.Config
	intelligencer gpss.IntelligenceService
}

// NewGpkafkaServer return a gpkafka server.
func NewGpkafkaServer(conf *common.Config, intelligencer gpss.IntelligenceService) *GpkafkaServer {
	return &GpkafkaServer{
		jobManager:    NewJobManager(),
		conf:          conf,
		intelligencer: intelligencer,
	}
}

// GetJobConfigKafkaMetadata coverts jobapi.MetadataConfig to shared.ConfigMetadata
func GetJobConfigKafkaMetadata(metadata *jobapi.MetadataConfig) shared.ConfigMetadata {
	return shared.ConfigMetadata{
		Schema: metadata.Schema,
	}
}

// GetJobConfigKafkaInputOption coverts jobapi.OptionConfig to shared.ConfigInputOption
func GetJobConfigKafkaInputOption(option *jobapi.OptionConfig) shared.ConfigInputOption {
	columns := make([]shared.Column, len(option.Columns))
	for i := range option.Columns {
		columns[i].Name = option.Columns[i].Name
		columns[i].Type = option.Columns[i].Type
	}
	formatOption := shared.ConfigInputOption{
		Columns:  columns,
		Format:   option.Format,
		Location: int(option.Location),
	}
	switch option.Format {
	case "KEYVALUE":
		key := GetJobConfigKafkaInputOption(option.KeyValueOption.Key)
		formatOption.KeyValueOption.KeyOption = &key
		value := GetJobConfigKafkaInputOption(option.KeyValueOption.Value)
		formatOption.KeyValueOption.ValueOption = &value
	case "AVRO":
		formatOption.AvroOption.SchemaURL = option.AvroOption.SchemaUrl
	case "DELIMITED":
		formatOption.DelimitedOption.Delimiter = option.DelimitedOption.Delimiter
	case "CUSTOM":
		formatOption.CustomOption.Name = option.CustomOption.Name
		formatOption.CustomOption.ParamStr = option.CustomOption.ParamStr
	}

	return formatOption
}

// GetJobConfigFileSource coverts jobapi.FileSource to fileconfig.ConfigFileSource
func GetJobConfigFileSource(source *jobapi.FileSource) fileconfig.ConfigFileSource {
	return fileconfig.ConfigFileSource{
		Url: source.Url,
	}
}

// GetJobConfigKafkaSource coverts jobapi.KafkaSource to kafkaconfig.ConfigKafkaSource
func GetJobConfigKafkaSource(source *jobapi.KafkaSource) kafkaconfig.ConfigKafkaSource {
	return kafkaconfig.ConfigKafkaSource{
		Brokers: source.Brokers,
		Topic:   source.Topic,
	}
}

// GetJobConfigInput coverts jobapi.InputConfig to shared.ConfigInput
func GetJobConfigInput(input *jobapi.InputConfig) shared.ConfigInput {
	return shared.ConfigInput{
		Option:     GetJobConfigKafkaInputOption(input.Option),
		ErrorLimit: input.ErrorLimit,
		Filter:     input.Filter,
	}
}

// GetJobConfigOutput coverts jobapi.OutputConfig to shared.ConfigOutput
func GetJobConfigOutput(output *jobapi.OutputConfig) shared.ConfigOutput {
	outputOption := shared.ConfigOutput{
		Table:  output.Table,
		Schema: output.Schema,
	}
	mapping := make([]shared.ColumnMap, len(output.Mappings))
	for i := range output.Mappings {
		mapping[i].Name = output.Mappings[i].Name
		mapping[i].Expression = output.Mappings[i].Expression
	}
	outputOption.Mapping = mapping

	outputOption.Mode = output.Mode
	outputOption.MatchColumns = output.MatchColumns
	outputOption.UpdateColumns = output.UpdateColumns
	outputOption.UpdateCondition = output.UpdateCondition

	return outputOption
}

// getJobConfigSchedule coverts jobapi.JobSchedule to shared.ConfigSchedule
func getJobConfigSchedule(schedule *jobapi.JobSchedule) (*shared.ConfigSchedule, error) {
	if schedule == nil {
		return nil, nil
	}
	sche := &shared.ConfigSchedule{
		RetryInterval: schedule.RetryInterval,
		MaxRetries:    int(schedule.MaxRetries),
	}
	err := sche.Validate()
	if err != nil {
		return nil, err
	}
	return sche, nil
}

// getFileJobConfig coverts jobapi request to fileconfig.Config
func getFileJobConfig(sjr *jobapi.SubmitJobRequest) (*fileconfig.Config, error) {
	request := sjr.GetConfig().GetFile()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := sjr.GetOption().GetMetadata().GetSchema()
	config := fileconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: GetJobConfigFileSource(request.Source),
		Input:  GetJobConfigInput(request.Input),
		Output: GetJobConfigOutput(request.Output),
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
	}
	err := config.Validate()
	if err != nil {
		return nil, err
	}
	return &config, nil
}

// getKafkaJobConfig coverts jobapi request to kafkaconfig.Config
func getKafkaJobConfigByRequest(sjr *jobapi.SubmitJobRequest) (*kafkaconfig.Config, error) {
	request := sjr.GetConfig().GetKafka()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := sjr.GetOption().GetMetadata().GetSchema()
	return getKafkaJobConfig(request, dbconf, schema)
}

// getKafkaJobConfig coverts jobapi request to kafkaconfig.Config
func getKafkaJobConfig(request *jobapi.KafkaJobConfig, dbconf *jobapi.Greenplum, schema string) (*kafkaconfig.Config, error) {
	maxRow, err := strconv.ParseInt(request.Commit.MaxRow, 10, 64)
	if err != nil {
		return nil, err
	}
	interval, err := strconv.ParseInt(request.Commit.Interval, 10, 64)
	if err != nil {
		return nil, err
	}
	timeout, err := strconv.ParseInt(request.Poll.Timeout, 10, 64)
	if err != nil {
		return nil, err
	}
	batchSize, err := strconv.Atoi(request.Poll.BatchSize)
	if err != nil {
		return nil, err
	}

	config := kafkaconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: GetJobConfigKafkaSource(request.Source),
		Input:  GetJobConfigInput(request.Input),
		Output: GetJobConfigOutput(request.Output),
		Commit: kafkaconfig.ConfigKafkaCommit{
			MaxRow:   maxRow,
			Interval: interval,
		},
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
		Poll: kafkaconfig.ConfigPoll{
			Timeout:   timeout,
			BatchSize: batchSize,
		},
		Task: kafkaconfig.ConfigTask{
			BatchSQL:      request.Task.BatchSql,
			BatchInterval: request.Task.BatchInterval,
		},
		Properties: request.Properties.Prop,
	}

	err = config.Validate()
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// SubmitJob submit a job by request and return JobID
func (s *GpkafkaServer) SubmitJob(ctx context.Context, request *jobapi.SubmitJobRequest) (resp *jobapi.SubmitJobResponse, err error) {
	config := &jobconfig.JobConfig{}
	// we should check if both kafka and file exists if we init a JobConfig without using NewJobConfig()
	if request.Config == nil {
		err = errors.New("Missing config")
		return
	}
	var dbconf *shared.GreenplumConnection
	if request.Config.Kafka != nil {
		config.Kafka, err = getKafkaJobConfigByRequest(request)
		if err != nil {
			return
		}
		dbconf = &config.Kafka.DBConnection
	}
	if request.Config.File != nil {
		config.File, err = getFileJobConfig(request)
		if err != nil {
			return
		}
		dbconf = &config.File.DBConnection
	}
	err = s.resetDBPasswordIfShadowed(dbconf)
	if err != nil {
		return
	}
	config.Schedule, err = getJobConfigSchedule(request.GetOption().GetSchedule())
	if err != nil {
		return
	}
	return s.SubmitJobByConfig(ctx, config, request)
}

// SubmitJobByConfig submit a job by kafka/file config directly
// there are also some config in SubmitJobRequest
func (s *GpkafkaServer) SubmitJobByConfig(ctx context.Context, conf *jobconfig.JobConfig, request *jobapi.SubmitJobRequest) (resp *jobapi.SubmitJobResponse, err error) {
	// Acquire write lock for job list
	s.jobManager.Guard().Lock()
	defer s.jobManager.Guard().Unlock()
	var id string
	name := request.GetOption().GetName()
	id, err = s.genJobID(name, conf)
	if nil != err {
		return
	}

	resp = &jobapi.SubmitJobResponse{}
	updateConfig, stoppedJobID, err := s.processConflictJob(request.GetOption().GetForce(), conf, id)
	if err != nil {
		return
	}
	if updateConfig {
		resp.Message = fmt.Sprintf("found job %v, and its configuration is updated successfully", id)
	}
	if stoppedJobID != "" {
		stoppedJobMsg := fmt.Sprintf("stopped job %v with same unique job ID", stoppedJobID)
		if resp.Message != "" {
			resp.Message += ", " + stoppedJobMsg
		} else {
			resp.Message = stoppedJobMsg
		}
	}

	var j job.Job
	if conf.Kafka != nil {
		j, err = kafkaload.NewJob(conf.Kafka, s.conf, s.flowManager, id)
		if err != nil {
			return
		}
	} else if conf.File != nil {
		j, err = fileload.NewFileJob(conf.File, s.conf, s.flowManager, id)
		if err != nil {
			return
		}
	}

	var schedule *job.Schedule
	if conf.Schedule != nil {
		schedule = &job.Schedule{
			Retries:       conf.Schedule.MaxRetries,
			RetryInterval: conf.Schedule.GetRetryInterval(),
		}
	}

	if success := s.jobManager.PutJob(id, j, schedule); !success {
		resp.JobId = name
		err = errors.Errorf("A job named %s already exists.", id)
	} else {
		resp.JobId = id
	}

	return
}

func (s *GpkafkaServer) stopJob(stoppingJob job.Job) (err error) {
	//try stop job
	status := stoppingJob.Stop(job.JobStopImmediately)
	//if stop failed
	if status.Code != job.JobStopped {
		err = errors.Errorf("Job %s stopped failed with status %+v", stoppingJob.ID(), status)
		return
	}
	return
}

func (s *GpkafkaServer) processJobWithDupName(force bool, id string) (updateConfig bool, err error) {
	//check job with same name
	existedJob, found := s.jobManager.GetJob(id)
	if !found {
		return
	}
	defer func() {
		if err != nil {
			return
		}
		//remove existed job
		configKey := existedJob.GetUniqueKey()
		uj, ok := s.jobManager.GetUniqueJob(configKey)
		if ok && uj.JobID == existedJob.ID() {
			// Remove from unique job list
			s.jobManager.DeleteUniqueJob(configKey)
		}
		s.jobManager.DeleteJob(existedJob.ID())
		updateConfig = true
	}()
	jobStatus := existedJob.GetStatus().Code
	if jobStatus != job.JobRunning {
		return
	}
	if force {
		if err = s.stopJob(existedJob); err != nil {
			return
		}
	} else {
		err = errors.Errorf("A same named job %s is already running", id)
		return
	}
	return
}

func (s *GpkafkaServer) processJobWithDupConfig(force bool, conf *jobconfig.JobConfig) (stoppedJobID string, err error) {
	//check job with same configure
	uj, ok := s.jobManager.GetUniqueJob(conf.GetConfigKey())
	if !ok {
		return
	}
	ujJob, found := s.jobManager.GetJob(uj.JobID)
	if !found {
		return
	}
	if ujJob.GetStatus().Code != job.JobRunning {
		return
	}
	if force {
		if err = s.stopJob(ujJob); err != nil {
			return
		}
		uj.SetStop()
		stoppedJobID = ujJob.ID()
	} else {
		err = errors.Errorf("A job named %s with same config is already running", ujJob.ID())
	}
	return
}

func (s *GpkafkaServer) processConflictJob(force bool, conf *jobconfig.JobConfig, id string) (updateConfig bool, stoppedJobID string, err error) {

	//first check if there is job with dup name, only stop it when in force load mode
	updateConfig, err = s.processJobWithDupName(force, id)
	if err != nil {
		return
	}

	//second check if there is job with dup config, only stop it when in force load mode
	stoppedJobID, err = s.processJobWithDupConfig(force, conf)
	if err != nil {
		return
	}
	return
}

func (s *GpkafkaServer) RemoveJob(ctx context.Context, req *jobapi.RemoveJobRequest) (*jobapi.RemoveJobResponse, error) {
	// Acquire write lock for job list
	s.jobManager.Guard().Lock()
	defer s.jobManager.Guard().Unlock()
	j, ok := s.jobManager.GetJob(req.JobId)
	if !ok {
		gplog.Error("Job can not be found %s", req.JobId)
		return &jobapi.RemoveJobResponse{}, errors.New("Job can not be found")
	}

	configKey := j.GetUniqueKey()
	uj, ok := s.jobManager.GetUniqueJob(configKey)

	if ok && uj.JobID == j.ID() {
		// Current job is the started unique job
		status := j.GetStatus()
		if status.Code == job.JobRunning {
			return &jobapi.RemoveJobResponse{}, errors.Errorf("Job %s is still running", j.ID())
		}
		// Remove from unique job list
		s.jobManager.DeleteUniqueJob(configKey)
	}

	s.jobManager.DeleteJob(req.JobId)

	return &jobapi.RemoveJobResponse{}, nil
}

func (s *GpkafkaServer) ListJobs(ctx context.Context, request *jobapi.ListJobRequest) (*jobapi.ListJobResponse, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	resp := &jobapi.ListJobResponse{}
	for _, j := range s.jobManager.jobs {
		info := j.GetInfo()
		statusCode := jobapi.JobStatusCode(info.Status.Code)
		if request.ListAll || statusCode == jobapi.JobStatusCode_JOB_RUNNING {
			jobInfo := &jobapi.JobInfo{
				Id:       info.ID,
				Host:     info.Host,
				Port:     info.Port,
				Database: info.Database,
				Schema:   info.Schema,
				Table:    info.Table,
				Topic:    info.Topic,
				Filter:   info.Filter,
				Status: &jobapi.JobStatus{
					Code: statusCode,
				},
			}
			resp.JobInfos = append(resp.JobInfos, jobInfo)
		}
	}
	return resp, nil
}

//TODO:this method is not implemented yet! Please finish it when possible
func (s *GpkafkaServer) GetJobConfig(ctx context.Context, req *jobapi.GetJobConfigRequest) (*jobapi.GetJobConfigResponse, error) {
	return &jobapi.GetJobConfigResponse{}, nil
}

// initJob inits job with some specific options, ex: force-reset
func (s *GpkafkaServer) initJob(j job.Job, request *jobapi.StartJobRequest) (err error) {
	defer func() {
		if nil != err {
			s.jobManager.Stop(j)
		}
	}()

	// Initialize options for each job type
	var opts interface{}
	switch j.(type) {
	case *kafkaload.KafkaJob:
		options := &kafkaload.JobInitOptions{
			QuitAtEOF:      request.QuitAtEof,
			RandomExtTable: request.RandomExternalTable,
		}
		if nil != request.ForceReset {
			options.OffsetType = int(request.ForceReset.GetType())
			options.OffsetValue = request.ForceReset.GetValue()
		}
		opts = options
	case *fileload.FileJob:
	}

	err = j.Init(opts)
	return
}

// StartJob starts a job
func (s *GpkafkaServer) StartJob(ctx context.Context, request *jobapi.StartJobRequest) (empty *jobapi.StartJobResponse, err error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()
	id := request.JobId
	j, ok := s.jobManager.GetJob(id)
	if !ok {
		gplog.Error("Job can not be found %s", id)
		return &jobapi.StartJobResponse{}, errors.New("Job can not be found")
	}
	runOK, runningJobID := s.jobManager.TryRun(j)
	if !runOK {
		return &jobapi.StartJobResponse{}, errors.Errorf("A job is running this config:%s.", runningJobID)
	}

	// Init job, clean resource if error
	err = s.initJob(j, request)
	if nil != err {
		return
	}

	go j.Start(s.jobManager)
	return &jobapi.StartJobResponse{}, nil
}

func (s *GpkafkaServer) StopJob(ctx context.Context, request *jobapi.StopJobRequest) (*jobapi.StopJobResponse, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()
	jobID := request.JobId
	gplog.Debug("Stop job %v", jobID)
	j, ok := s.jobManager.GetJob(jobID)
	if !ok {
		gplog.Debug("Job can not be found %s", jobID)
		return &jobapi.StopJobResponse{}, errors.New("Job can not be found")
	}
	status := j.Stop(job.GetStopMode(request.Mode))
	return &jobapi.StopJobResponse{
		Status: &jobapi.JobStatus{
			Code: jobapi.JobStatusCode(status.Code),
			Msg:  status.ErrMsg,
		},
	}, nil
}

func (s *GpkafkaServer) WaitJob(ctx context.Context, req *jobapi.WaitJobRequest) (*jobapi.WaitJobResponse, error) {
	// Acquire read lock for job list
	l := s.jobManager.Guard()
	l.RLock()
	job, ok := s.jobManager.GetJob(req.JobId)
	l.RUnlock()
	if !ok {
		return &jobapi.WaitJobResponse{}, status.Error(codes.NotFound, "Job not found")
	}

	jobStatus := job.Wait()

	return &jobapi.WaitJobResponse{
		Status: &jobapi.JobStatus{
			Code: jobapi.JobStatusCode(jobStatus.Code),
			Msg:  jobStatus.ErrMsg},
	}, nil
}

func (s *GpkafkaServer) GetJobStatus(ctx context.Context, req *jobapi.GetJobStatusRequest) (*jobapi.GetJobStatusResponse, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	job, ok := s.jobManager.GetJob(req.JobId)
	if !ok {
		return &jobapi.GetJobStatusResponse{}, status.Error(codes.NotFound, "Job not found")
	}
	status := job.GetStatus()

	var jobStatus jobapi.JobStatus
	jobStatus.Code = jobapi.JobStatusCode(status.Code)
	jobStatus.Msg = status.ErrMsg
	jobStatus.Time, _ = ptypes.TimestampProto(status.ChangeTime)
	return &jobapi.GetJobStatusResponse{Status: &jobStatus}, nil
}

func (s *GpkafkaServer) GetJobPartitionStatus(ctx context.Context, req *jobapi.GetJobPartitionStatusRequest) (*jobapi.GetJobPartitionStatusResponse, error) {
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	j, ok := s.jobManager.GetJob(req.JobId)
	if !ok {
		return &jobapi.GetJobPartitionStatusResponse{}, status.Error(codes.NotFound, "Job not found")
	}
	kj := j.(*kafkaload.KafkaJob)
	if req.PartitionId < 0 || req.PartitionId >= int32(len(kj.Reader.Workers)) {
		return &jobapi.GetJobPartitionStatusResponse{}, status.Error(codes.NotFound, "Partition not found")

	}
	offset, eof := kj.Reader.Workers[req.PartitionId].GetOffsetInfo()
	resp := &jobapi.GetJobPartitionStatusResponse{
		Offset: offset,
		Eof:    eof,
	}

	return resp, nil
}

// GetKafkaHistoryByConfigAndMode return kafka history
// since the rpc request field: from, to, mode is not used right now.
func GetKafkaHistoryByConfigAndMode(config *kafkaconfig.Config, mode jobapi.HistoryRequestMode) (records []kafkaload.KafkaHistoryRecordV1, err error) {
	return getKafkaHistory(config, nil, nil, mode, 0)
}

// getKafkaHistory return kafka history without rpc request
func getKafkaHistory(config *kafkaconfig.Config, from, to *ptm.Timestamp, mode jobapi.HistoryRequestMode, maxCount int64) (records []kafkaload.KafkaHistoryRecordV1, err error) {
	hopts, err := getKafkaHistoryOptions(config, from, to, mode, maxCount)
	if nil != err {
		return
	}
	records, err = kafkaload.GetLoadHistory(hopts)
	return
}

// getKafkaHistoryOptions return kafka history records by rpc request
func getKafkaHistoryOptions(config *kafkaconfig.Config, from, to *ptm.Timestamp, mode jobapi.HistoryRequestMode, maxCount int64) (*kafkaload.HistoryOptions, error) {
	start, err := getStartTime(from)
	if nil != err {
		return nil, err
	}
	end, err := getEndTime(to)
	if nil != err {
		return nil, err
	}
	hopts := &kafkaload.HistoryOptions{
		Config: config,
		Start:  start,
		End:    end,
		Limit:  maxCount,
		Mode:   kafkaload.RequestMode(mode),
	}
	return hopts, nil
}

func getStartTime(from *ptm.Timestamp) (start time.Time, err error) {
	defer func() { err = util.ErrWrap(err, "start time invalid") }()
	if nil == from {
		from, _ = ptypes.TimestampProto(time.Time{})
	}
	start, err = ptypes.Timestamp(from)
	return
}

func getEndTime(to *ptm.Timestamp) (end time.Time, err error) {
	defer func() { err = util.ErrWrap(err, "end time invalid") }()
	if nil == to {
		to = ptypes.TimestampNow()
	}
	end, err = ptypes.Timestamp(to)
	return
}

// GetLoadHistory Why history rpc need config? Why not JobID or sth else.
func (s *GpkafkaServer) GetLoadHistory(ctx context.Context, req *jobapi.GetLoadHistoryRequest) (*jobapi.GetLoadHistoryResponse, error) {
	if req.Config == nil || req.Config.Kafka == nil {
		return nil, errors.New("Missing Kafka config")
	}
	/*
	* Caution:
	* A File job cannot be used for theis api Currently.
	 */
	targetDB := req.GetTarget().GetGpdb()
	config, err := getKafkaJobConfig(req.Config.Kafka, targetDB, "")
	if err != nil {
		return &jobapi.GetLoadHistoryResponse{}, nil
	}

	config.Metadata.Schema = req.GetMetadata().GetSchema() //set config.Metadata.Schema here because Metadata has been removed from config.Kafka/File
	records, err := getKafkaHistory(config, req.From, req.To, req.Mode, req.MaxCount)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	jobHistoryRecords := make([]*jobapi.JobHistoryRecord, len(records))

	for i := range records {
		jobHistoryRecords[i] = &jobapi.JobHistoryRecord{}
		//Convert time.Time to Timestamp
		jobHistoryRecords[i].StartTime, err = ptypes.TimestampProto(records[i].StartTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get start time invalid")
		}
		jobHistoryRecords[i].EndTime, err = ptypes.TimestampProto(records[i].EndTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get end time invalid")
		}
		jobHistoryRecords[i].BeginOffset = records[i].BeginOffset
		jobHistoryRecords[i].EndOffset = records[i].EndOffset
		jobHistoryRecords[i].PartitionId = records[i].PartitionID
	}
	return &jobapi.GetLoadHistoryResponse{Records: jobHistoryRecords}, nil
}

// GetProgressStream return a stream channel for progress
func (s *GpkafkaServer) GetProgressStream(ctx context.Context, req *jobapi.GetCurrentProgressRequest) (<-chan *kafkaload.BatchProgress, error) {
	g := s.jobManager.Guard().RLocker()
	g.Lock()
	j, ok := s.jobManager.GetJob(req.JobId)
	g.Unlock()
	if !ok {
		return nil, status.Error(codes.NotFound, "Job not found")
	}
	kj, ok := j.(*kafkaload.KafkaJob)
	stream := make(chan *kafkaload.BatchProgress)

	// Only Kafka job has progress feature.
	if ok {
		err := kj.ReadProgress(ctx, stream)
		return stream, err
	}

	// Return an empty channel for other job type,
	// it will be closed when job is stopped.
	go func() {
		j.Wait()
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
				MsgSize: p.MsgSize})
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
		gplog.Debug("get progress of job %s: %v, %v", req.GetJobId(), progress, err)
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
func (s *GpkafkaServer) genJobID(name string, conf *jobconfig.JobConfig) (id string, err error) {
	if "" != name {
		id = name
		return
	}
	id = conf.GetConfigKey()
	return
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
