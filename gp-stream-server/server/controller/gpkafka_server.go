package controller

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"time"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pkg/errors"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/golang/protobuf/ptypes"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
	"golang.org/x/net/context"
)

type GpkafkaServer struct {
	jobManager     *JobManager
	gpfdistServer  gpfdist.Server
	GpfdistAddress string
}

func NewGpkafkaServer() *GpkafkaServer {
	server := GpkafkaServer{
		jobManager: NewJobManager(),
	}
	return &server
}

// NewID TODO maybe duplicated with the NewID() in kafkaload/end2end/test_utils/loader_gpsscli.go
func NewID() (id string, err error) {
	buffer := make([]byte, 16)
	_, err = rand.Read(buffer)
	if nil != err {
		return
	}
	id = hex.EncodeToString(buffer)
	return
}

func GetJobConfigKafkaMetadata(metadata *api.MetadataConfig) kafkaconfig.ConfigKafkaMetadata {
	return kafkaconfig.ConfigKafkaMetadata{
		Schema: metadata.Schema,
	}
}

func GetJobConfigKafkaInputOption(option *api.OptionConfig) kafkaconfig.ConfigKafkaInputOption {
	columns := make([]kafkaconfig.Column, len(option.Columns))
	for i := range option.Columns {
		columns[i].Name = option.Columns[i].Name
		columns[i].Type = option.Columns[i].Type
	}
	formatOption := kafkaconfig.ConfigKafkaInputOption{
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
		formatOption.AvroOption.SchemaURL = option.AvroOption.SchemaURL
	case "DELIMITED":
		formatOption.DelimitedOption.Delimiter = option.DelimitedOption.Delimiter
	case "CUSTOM":
		formatOption.CustomOption.Name = option.CustomOption.Name
		formatOption.CustomOption.ParamStr = option.CustomOption.ParamStr
	}

	return formatOption
}

func GetJobConfigKafkaInput(input *api.InputConfig) kafkaconfig.ConfigKafkaInput {
	return kafkaconfig.ConfigKafkaInput{
		Option: GetJobConfigKafkaInputOption(input.Option),
		Source: kafkaconfig.ConfigKafkaInputSource{
			Brokers:    input.Source.Brokers,
			Topic:      input.Source.Topic,
			Encryption: input.Source.Encryption,
		},
		ErrorLimit: input.ErrorLimit,
		Filter:     input.Filter,
	}
}

func GetJobConfigKafkaOutput(output *api.OutputConfig) kafkaconfig.ConfigKafkaOutput {
	outputOption := kafkaconfig.ConfigKafkaOutput{
		Table:  output.Table,
		Schema: output.Schema,
	}
	mapping := make([]kafkaconfig.ColumnMap, len(output.Mapping))
	for i := range output.Mapping {
		mapping[i].Name = output.Mapping[i].Name
		mapping[i].Expression = output.Mapping[i].Expression
	}
	outputOption.Mapping = mapping

	outputOption.Mode = output.Mode
	outputOption.MatchColumns = output.MatchColumns
	outputOption.UpdateColumns = output.UpdateColumns
	outputOption.UpdateCondition = output.UpdateCondition

	return outputOption
}

func GetJobConfig(request *api.JobConfig) (*kafkaconfig.Config, error) {
	maxRow, err := strconv.ParseInt(request.Kafka.Commit.MaxRow, 10, 64)
	if err != nil {
		return nil, err
	}
	interval, err := strconv.ParseInt(request.Kafka.Commit.Interval, 10, 64)
	if err != nil {
		return nil, err
	}
	timeout, err := strconv.ParseInt(request.Kafka.Poll.Timeout, 10, 64)
	if err != nil {
		return nil, err
	}
	batchSize, err := strconv.Atoi(request.Kafka.Poll.BatchSize)
	if err != nil {
		return nil, err
	}

	config := kafkaconfig.Config{
		Database: request.Database,
		User:     request.User,
		Password: request.Password,
		Host:     request.Host,
		Port:     int(request.Port),
		Kafka: kafkaconfig.ConfigKafka{
			Input:  GetJobConfigKafkaInput(request.Kafka.Input),
			Output: GetJobConfigKafkaOutput(request.Kafka.Output),
			Commit: kafkaconfig.ConfigKafkaCommit{
				MaxRow:   maxRow,
				Interval: interval,
			},
			Metadata: kafkaconfig.ConfigKafkaMetadata{
				Schema: request.Kafka.Metadata.Schema,
			},
			Poll: kafkaconfig.ConfigPoll{
				Timeout:   timeout,
				BatchSize: batchSize,
			},
			Task: kafkaconfig.ConfigTask{
				BatchSQL:      request.Kafka.Task.BatchSQL,
				BatchInterval: request.Kafka.Task.BatchInterval,
			},
			Properties: request.Kafka.Properties.Prop,
		},
	}

	return &config, nil
}

// SubmitJob submit a job by request and return JobID
func (s *GpkafkaServer) SubmitJob(ctx context.Context, request *api.SubmitJobRequest) (jobID *api.JobID, err error) {
	// Acquire write lock for job list
	s.jobManager.Guard().Lock()
	defer s.jobManager.Guard().Unlock()
	config, err := GetJobConfig(request.Config)
	if err != nil {
		return
	}
	id, err := s.genJobID(request.Name)
	if nil != err {
		return
	}
	var job *kafkaload.KafkaJob
	job, err = kafkaload.NewJob(config, s.GpfdistAddress, s.gpfdistServer, id)
	if err != nil {
		return
	}
	if success := s.jobManager.PutJob(id, job); !success {
		jobID = &api.JobID{ID: request.Name}
		err = errors.Errorf("A job named %s already exists.", request.Name)
	} else {
		jobID = &api.JobID{ID: id}
	}
	return
}

func (s *GpkafkaServer) RemoveJob(ctx context.Context, jobID *api.JobID) (*api.Empty, error) {
	// Acquire write lock for job list
	s.jobManager.Guard().Lock()
	defer s.jobManager.Guard().Unlock()
	job, ok := s.jobManager.GetJob(jobID.ID)
	if !ok {
		gplog.Info("Job can not be found %s", jobID.ID)
		return &api.Empty{}, errors.New("Job can not be found")
	}

	configKey := kafkaconfig.GetConfigKey(job.Config)
	uj, ok := s.jobManager.GetUniqueJob(configKey)

	if ok && uj.JobID == job.ID {
		// Current job is the started unique job
		status := job.GetStatus()
		if status.Code == kafkaload.JobRunning {
			return &api.Empty{}, errors.Errorf("Job %s is still running", job.ID)
		}
		// Remove from unique job list
		s.jobManager.DeleteUniqueJob(configKey)
	}

	s.jobManager.DeleteJob(jobID.ID)

	return &api.Empty{}, nil
}

func (s *GpkafkaServer) ListJobs(ctx context.Context, request *api.ListJobRequest) (*api.JobInfoList, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	list := &api.JobInfoList{}
	for _, job := range s.jobManager.jobs {
		info := job.GetInfo()
		statusCode := api.JobStatusCode(info.Status.Code)
		if request.ListAll || statusCode == api.JobStatusCode_Running {
			jobInfo := &api.JobInfo{
				ID:       info.ID,
				Host:     info.Host,
				Port:     info.Port,
				Database: info.Database,
				Schema:   info.Schema,
				Table:    info.Table,
				Topic:    info.Topic,
				Filter:   info.Filter,
				Status: &api.JobStatus{
					Code: statusCode,
				},
			}
			list.JobList = append(list.JobList, jobInfo)
		}
	}
	return list, nil
}

func (s *GpkafkaServer) GetJobConfig(ctx context.Context, job *api.JobID) (*api.JobConfig, error) {
	return &api.JobConfig{}, nil
}

// initJob inits job with some specific options, ex: force-reset
func (s *GpkafkaServer) initJob(job *kafkaload.KafkaJob, request *api.StartJobRequest) (err error) {
	defer func() {
		if nil != err {
			err = util.ErrWrap(err, "InitJob")
			s.jobManager.Stop(job)
			job.Cleanup(err.Error())
		}
	}()

	options := &kafkaload.JobInitOptions{
		QuitAtEOF:      request.QuitAtEOF,
		NoReuse:        request.NoReuse,
		RandomExtTable: request.RandomExternalTable,
	}
	if nil != request.ForceReset {
		options.OffsetType = int(request.ForceReset.GetType())
		options.OffsetValue = request.ForceReset.GetValue()
	}
	err = job.InitJob(options)
	return
}

// StartJob starts a job
// What is api.Empty use?
func (s *GpkafkaServer) StartJob(ctx context.Context, request *api.StartJobRequest) (empty *api.Empty, err error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()
	id := request.JobID.ID
	job, ok := s.jobManager.GetJob(id)
	if !ok {
		gplog.Info("Job can not be found %s", id)
		return &api.Empty{}, errors.New("Job can not be found")
	}
	runOK, runningJobID := s.jobManager.TryRun(job)
	if !runOK {
		return &api.Empty{}, errors.Errorf("A job is running this config:%s.", runningJobID)
	}
	err = s.initJob(job, request)
	if nil != err {
		return
	}
	go job.Start(s.jobManager)
	return &api.Empty{}, nil
}

func getStopMode(mode api.StopMode) int {
	switch mode {
	case api.StopMode_EOF:
		return kafkaload.EOF
	default:
		return kafkaload.Immediately
	}
}
func (s *GpkafkaServer) StopJob(ctx context.Context, request *api.StopJobRequest) (*api.JobStatus, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()
	jobID := request.JobID.ID
	gplog.Info("Stop job %v", jobID)
	job, ok := s.jobManager.GetJob(jobID)
	if !ok {
		gplog.Info("Job can not be found %s", jobID)
		return &api.JobStatus{}, errors.New("Job can not be found")
	}
	status := job.Stop(getStopMode(request.Mode))
	return &api.JobStatus{
		Code: api.JobStatusCode(status.Code),
		Msg:  status.ErrMsg}, nil
}

func (s *GpkafkaServer) WaitJob(ctx context.Context, jobID *api.JobID) (*api.JobStatus, error) {
	// Acquire read lock for job list
	l := s.jobManager.Guard()
	l.RLock()
	job, ok := s.jobManager.GetJob(jobID.ID)
	l.RUnlock()
	if !ok {
		return &api.JobStatus{}, status.Error(codes.NotFound, "Job not found")
	}

	jobStatus := job.Wait()

	return &api.JobStatus{
		Code: api.JobStatusCode(jobStatus.Code),
		Msg:  jobStatus.ErrMsg}, nil
}

func (s *GpkafkaServer) GetJobStatus(ctx context.Context, jobID *api.JobID) (*api.JobStatus, error) {
	// Acquire read lock for job list
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	job, ok := s.jobManager.GetJob(jobID.ID)
	if !ok {
		return &api.JobStatus{}, status.Error(codes.NotFound, "Job not found")
	}
	status := job.GetStatus()

	var jobStatus api.JobStatus
	jobStatus.Code = api.JobStatusCode(status.Code)
	jobStatus.Msg = status.ErrMsg
	jobStatus.Time, _ = ptypes.TimestampProto(status.ChangeTime)
	return &jobStatus, nil
}

func (s *GpkafkaServer) GetJobPartitionStatus(ctx context.Context, req *api.JobPartition) (*api.JobPartitionStatus, error) {
	s.jobManager.Guard().RLock()
	defer s.jobManager.Guard().RUnlock()

	job, ok := s.jobManager.GetJob(req.JobID)
	if !ok {
		return &api.JobPartitionStatus{}, status.Error(codes.NotFound, "Job not found")
	}
	if req.PartitionID < 0 || req.PartitionID >= int32(len(job.Reader.Workers)) {
		return &api.JobPartitionStatus{}, status.Error(codes.NotFound, "Partition not found")

	}
	offset, eof := job.Reader.Workers[req.PartitionID].GetOffsetInfo()
	status := &api.JobPartitionStatus{
		Offset: offset,
		EOF:    eof,
	}

	return status, nil
}

func (s *GpkafkaServer) GetLoadHistory(ctx context.Context, req *api.HistoryRequest) (*api.JobHistory, error) {
	config, err := GetJobConfig(req.Config)
	if err != nil {
		return &api.JobHistory{}, nil
	}
	if req.From == nil {
		req.From, _ = ptypes.TimestampProto(time.Time{})
	}
	if req.To == nil {
		req.To = ptypes.TimestampNow()
	}
	//Convert Timestamp to time.Time
	start, err := ptypes.Timestamp(req.From)
	if nil != err {
		return nil, util.ErrWrap(err, "start time invalid")
	}
	end, err := ptypes.Timestamp(req.To)
	if nil != err {
		return nil, util.ErrWrap(err, "end time invalid")
	}
	hopts := &kafkaload.HistoryOptions{
		Config: config,
		Start:  start,
		End:    end,
		Limit:  req.MaxCount,
		Mode:   kafkaload.RequestMode(req.Mode),
		Htp:    kafkaconfig.NewDefaultHistoryTableProvider(),
	}
	records, err := kafkaload.GetLoadHistory(hopts)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	jobHistoryRecords := make([]*api.JobHistoryRecord, len(records))

	for i := range records {
		jobHistoryRecords[i] = &api.JobHistoryRecord{}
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
		jobHistoryRecords[i].PartitionID = records[i].PartitionID
	}
	return &api.JobHistory{Records: jobHistoryRecords}, nil
}

func (s *GpkafkaServer) GetCurrentProgress(jobID *api.JobID, server api.Gpkafka_GetCurrentProgressServer) error {
	g := s.jobManager.Guard().RLocker()
	g.Lock()
	job, ok := s.jobManager.GetJob(jobID.ID)
	g.Unlock()
	if !ok {
		return status.Error(codes.NotFound, "Job not found")
	}

	for {
		gplog.Debug("start to get progress")
		lastProgress := job.ReadProgress()
		if lastProgress == nil {
			return nil
		}

		progress := &api.JobProgress{
			InsertedRecords: lastProgress.InsertedRows,
			RejectedRecords: lastProgress.RejectedRows,
		}

		for _, p := range lastProgress.Partitions {
			startTime, err := ptypes.TimestampProto(p.StartTime)
			if nil != err {
				return util.ErrWrap(err, "get start time invalid")
			}

			endTime, err := ptypes.TimestampProto(p.EndTime)
			if nil != err {
				return util.ErrWrap(err, "get end time invalid")
			}

			progress.PartitionRecords = append(progress.PartitionRecords,
				&api.JobProgressRecord{
					Record: &api.JobHistoryRecord{
						StartTime:   startTime,
						EndTime:     endTime,
						BeginOffset: p.BeginOffset,
						EndOffset:   p.EndOffset,
						PartitionID: p.PartitionID},
					MsgSize: p.MsgSize})
		}
		err := server.Send(progress)
		if err != nil {
			// Maybe client disconnected
			return status.Error(codes.Internal, "RPC Send failed")
		}
	}
}

// genJobID return an ID by input name, if name is empty, use NewID() to generate one
func (s *GpkafkaServer) genJobID(name string) (id string, err error) {
	if "" != name {
		id = name
		return
	}
	id, err = NewID()
	return
}
