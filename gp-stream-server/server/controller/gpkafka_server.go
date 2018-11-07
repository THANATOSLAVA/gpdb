package controller

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/pkg/errors"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/golang/protobuf/ptypes"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"golang.org/x/net/context"
)

type GpkafkaServer struct {
	jobs  map[string]*kafkaload.Job
	flows map[string]flow.ThrottleFlow
	//get jobId and get job status
	configJobMap map[string]string
	lock         sync.Mutex

	gpkafkaPrefix string
	gpfdistServer gpfdist.Server

	GpfdistAddress string
}

func NewGpkafkaServer() *GpkafkaServer {
	server := GpkafkaServer{
		jobs:          make(map[string]*kafkaload.Job),
		flows:         make(map[string]flow.ThrottleFlow),
		configJobMap:  make(map[string]string),
		gpkafkaPrefix: "gpkafkaload",
	}
	return &server
}

func (s *GpkafkaServer) RegisterFlow(flow flow.Flow, key string) error {
	return nil
}
func (s *GpkafkaServer) GetFlow(key string) flow.Flow {
	s.lock.Lock()
	defer s.lock.Unlock()

	f, ok := s.flows[key]
	if ok {
		return f
	}
	return nil
}

func NewID() string {
	buffer := make([]byte, 16)
	n, err := rand.Read(buffer)
	gplog.FatalOnError(err)
	if n != 16 {
		gplog.Fatal(errors.Errorf("Can't generate ID"), "")
	}
	return hex.EncodeToString(buffer)
}

func GetJobConfigKafkaMetadata(metadata *api.MetadataConfig) common.ConfigKafkaMetadata {
	return common.ConfigKafkaMetadata{
		Schema: metadata.Schema,
	}
}

func GetJobConfigKafkaInputOption(option *api.OptionConfig) common.ConfigKafkaInputOption {
	columns := make([]common.Column, len(option.Columns))
	for i := range option.Columns {
		columns[i].Name = option.Columns[i].Name
		columns[i].Type = option.Columns[i].Type
	}
	formatOption := common.ConfigKafkaInputOption{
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

func GetJobConfigKafkaInput(input *api.InputConfig) common.ConfigKafkaInput {
	return common.ConfigKafkaInput{
		Option: GetJobConfigKafkaInputOption(input.Option),
		Source: common.ConfigKafkaInputSource{
			Brokers: input.Source.Brokers,
			Topic:   input.Source.Topic,
		},
		ErrorLimit: input.ErrorLimit,
	}
}

func GetJobConfigKafkaOutput(output *api.OutputConfig) common.ConfigKafkaOutput {
	outputOption := common.ConfigKafkaOutput{
		Table:  output.Table,
		Schema: output.Schema,
	}
	mapping := make([]common.ColumnMap, len(output.Mapping))
	for i := range output.Mapping {
		mapping[i].Name = output.Mapping[i].Name
		mapping[i].Expression = output.Mapping[i].Expression
	}
	outputOption.Mapping = mapping

	return outputOption
}

func GetJobConfig(request *api.JobConfig) *common.Config {
	config := common.Config{
		Database: request.Database,
		User:     request.User,
		Host:     request.Host,
		Port:     int(request.Port),
		Kafka: common.ConfigKafka{
			Input:  GetJobConfigKafkaInput(request.Kafka.Input),
			Output: GetJobConfigKafkaOutput(request.Kafka.Output),
			Commit: common.ConfigKafkaCommit{
				MaxRow:   request.Kafka.Commit.MaxRow,
				Interval: request.Kafka.Commit.Interval,
			},
			Metadata: common.ConfigKafkaMetadata{
				Schema: request.Kafka.Metadata.Schema,
			},
			Poll: common.ConfigPoll{
				Timeout:   request.Kafka.Poll.Timeout,
				BatchSize: request.Kafka.Poll.BatchSize,
			},
		},
	}

	return &config
}

func (s *GpkafkaServer) isJobRunnable(key string) bool {
	jobID, ok := s.configJobMap[key]
	if ok {
		job, jobFound := s.jobs[jobID]
		if jobFound {
			status := job.GetStatus()
			if status.Code == kafkaload.JobError || status.Code == kafkaload.JobStopped {
				return true
			}
			return false
		}
		return true
	}
	return true
}

func (s *GpkafkaServer) SubmitJob(ctx context.Context, request *api.JobConfig) (*api.JobID, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	id := NewID()
	config := GetJobConfig(request)
	key := common.GetConfigKey(config)
	if !s.isJobRunnable(key) {
		return &api.JobID{}, errors.Errorf("Job %s is running this config.", s.configJobMap[key])
	}
	job := kafkaload.NewJob(config, request.QuitAtEOF,
		request.ForceResetEarliest, request.ForceResetLatest,
		s.GpfdistAddress, s.gpkafkaPrefix)

	s.jobs[id] = job
	s.configJobMap[key] = id
	s.gpfdistServer.AddFlow(s.gpkafkaPrefix, job.ExternalTable, job.Flow)
	go job.Start()
	return &api.JobID{ID: id}, nil
}

func (s *GpkafkaServer) RemoveJob(ctx context.Context, request *api.JobID) (*api.Empty, error) {
	return &api.Empty{}, nil
}

func (s *GpkafkaServer) ListJobID(ctx context.Context, empty *api.Empty) (*api.JobIDList, error) {
	return &api.JobIDList{}, nil
}

func (s *GpkafkaServer) GetJobConfig(ctx context.Context, job *api.JobID) (*api.JobConfig, error) {
	return &api.JobConfig{}, nil
}

func (s *GpkafkaServer) StartJob(ctx context.Context, job *api.JobID) (*api.Empty, error) {
	return &api.Empty{}, nil
}

func (s *GpkafkaServer) StopJob(ctx context.Context, job *api.JobID) (*api.JobStatus, error) {
	gplog.Info("Stop job %v", job.ID)
	jobRunning := s.jobs[job.ID]
	if jobRunning == nil {
		gplog.Info("Job can not be found %s", job.ID)
		return &api.JobStatus{}, errors.New("Job can not be found")
	}
	status := jobRunning.Stop()
	return &api.JobStatus{
		Code: api.JobStatusCode(status.Code),
		Msg:  status.ErrMsg}, nil
}

func (s *GpkafkaServer) WaitJob(ctx context.Context, job *api.JobID) (*api.JobStatus, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	j, ok := s.jobs[job.ID]
	if !ok {
		return &api.JobStatus{}, status.Error(codes.NotFound, "Job not found")
	}
	status := j.Wait()
	return &api.JobStatus{
		Code: api.JobStatusCode(status.Code),
		Msg:  status.ErrMsg}, nil
}

func (s *GpkafkaServer) GetJobStatus(ctx context.Context, job *api.JobID) (*api.JobStatus, error) {
	j, ok := s.jobs[job.ID]
	if !ok {
		return &api.JobStatus{}, status.Error(codes.NotFound, "Job not found")
	}
	status := j.GetStatus()

	var jobStatus api.JobStatus
	jobStatus.Code = api.JobStatusCode(status.Code)
	jobStatus.Msg = status.ErrMsg
	jobStatus.Time, _ = ptypes.TimestampProto(status.ChangeTime)
	return &jobStatus, nil
}

func (s *GpkafkaServer) GetLoadHistory(ctx context.Context, req *api.HistoryRequest) (*api.JobHistory, error) {
	config := GetJobConfig(req.Config)
	if req.From == nil {
		req.From, _ = ptypes.TimestampProto(time.Time{})
	}
	if req.To == nil {
		req.To = ptypes.TimestampNow()
	}
	//Convert Timestamp to time.Time
	start, err := ptypes.Timestamp(req.From)
	gplog.FatalOnError(err, "Start time")
	end, err := ptypes.Timestamp(req.To)
	gplog.FatalOnError(err, "End time")
	records := kafkaload.GetLoadHistory(config, start, end, req.MaxCount, kafkaload.RequestMode(req.Mode))
	jobHistoryRecords := make([]*api.JobHistoryRecord, len(records))

	for i := range records {
		jobHistoryRecords[i] = &api.JobHistoryRecord{}
		//Convert time.Time to Timestamp
		jobHistoryRecords[i].StartTime, err = ptypes.TimestampProto(records[i].StartTime)
		gplog.FatalOnError(err, "Get start time")
		jobHistoryRecords[i].EndTime, err = ptypes.TimestampProto(records[i].EndTime)
		gplog.FatalOnError(err, "Get endoff time")
		jobHistoryRecords[i].BeginOffset = records[i].BeginOffset
		jobHistoryRecords[i].EndOffset = records[i].EndOffset
		jobHistoryRecords[i].PartitionID = records[i].PartitionID
	}
	return &api.JobHistory{Records: jobHistoryRecords}, nil
}
func (s *GpkafkaServer) GetCurrentProgress(job *api.JobID, server api.Gpkafka_GetCurrentProgressServer) error {
	return nil
}
