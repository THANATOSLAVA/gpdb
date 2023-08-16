package controller

import (
	//nolint:staticcheck
	"github.com/golang/protobuf/ptypes"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	common2 "github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/server/loader/s3load"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"time"
)

var statusMapping = map[gpss.JobStatus]api.JobStatusCode{
	gpss.JobStatusUnspecified: api.JobStatusCode_JOB_UNSPECIFIED,
	gpss.JobStatusSubmitted:   api.JobStatusCode_JOB_SUBMITTED,
	gpss.JobStatusStopped:     api.JobStatusCode_JOB_STOPPED,
	gpss.JobStatusRunning:     api.JobStatusCode_JOB_RUNNING,
	gpss.JobStatusError:       api.JobStatusCode_JOB_ERROR,
	gpss.JobStatusRemoved:     api.JobStatusCode_JOB_REMOVED,
	gpss.JobStatusSuccess:     api.JobStatusCode_JOB_SUCCESS,
	gpss.JobStatusPending:     api.JobStatusCode_JOB_PENDING,
}

var errJobStatusMap = errors.New("job status mapping failed")

// KafkaloadBatchProgress2APIJobPregress converts kafka BatchProgress to RPC response
func KafkaloadBatchProgress2APIJobPregress(bp *kafkaload.BatchProgress) (*api.GetCurrentProgressResponse, error) {
	progress := &api.GetCurrentProgressResponse{
		InsertedRecordNum: bp.InsertedRows,
		RejectedRecordNum: bp.RejectedRows,
	}
	for _, p := range bp.Partitions {
		//nolint:staticcheck
		startTime, err := ptypes.TimestampProto(p.StartTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get start time invalid")
		}

		//nolint:staticcheck
		endTime, err := ptypes.TimestampProto(p.EndTime)
		if nil != err {
			return nil, util.ErrWrap(err, "get end time invalid")
		}
		progress.PartitionRecords = append(progress.PartitionRecords,
			&api.JobProgressRecord{
				Record: &api.JobHistoryRecord{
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

// convert BatchResponse to SuccessJobs and FailedReason
func batchRespToJobResponse(batchResp gpss.BatchOperationResponse) (successList, failList []*api.JobResponse) {
	sList, fList := batchResp.GetList()
	successList = fillJobResponseList(sList)
	failList = fillJobResponseList(fList)
	return
}

func fillJobResponseList(list []gpss.OperationResponse) []*api.JobResponse {
	respList := make([]*api.JobResponse, len(list))
	for i, item := range list {
		info, errMsg := item.GetAll()
		jobResponse := &api.JobResponse{
			JobId:        info.ID,
			JobName:      info.Name,
			FailedReason: errMsg,
		}
		respList[i] = jobResponse
	}
	return respList
}

func batchToJobInfoPB(list []gpss.ListResponse) (pbInfos []*api.JobInfo, err error) {
	pbInfos = make([]*api.JobInfo, len(list))
	for i, l := range list {
		pbInfo, err := toJobInfoPB(l)
		if nil != err {
			return nil, err
		}
		pbInfos[i] = pbInfo
	}
	return
}

// convert gpss.ListResponse to api.JobInfo
func toJobInfoPB(list gpss.ListResponse) (pbInfo *api.JobInfo, err error) {
	job, statusDesc := list.GetAll()
	if simple, ok := job.(*gpss.SimpleJob); ok {
		return simpleJobToJobInfoPB(simple)
	}
	switch {
	case nil == job:
		err = gpss.ErrUnknowJobType
	case isKafkaJob(job):
		pbInfo, err = kafkaToJobInfoPB(job)
	case isFileJob(job):
		pbInfo, err = fileToJobInfoPB(job)
	case isS3Job(job):
		pbInfo, err = s3ToJobInfoPB(job)
	case isRabbitMQJob(job):
		pbInfo, err = rabbitmqToJobInfoPB(job)
	default:
		err = gpss.ErrUnknowJobType
	}
	if err != nil {
		return nil, err
	}
	status, err := toStatusPB(statusDesc)
	if err != nil {
		return nil, err
	}
	pbInfo.Status = status
	return
}

func isRabbitMQJob(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeRabbitMQ
}

func isKafkaJob(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeKafka
}

func isFileJob(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeFile
}

func isS3Job(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeS3
}

func materializeToKafkaJob(job gpss.Job) *kafkaload.KafkaJob {
	return job.(*kafkaload.KafkaJob)
}

func materializeToFileJob(job gpss.Job) *fileload.FileJob {
	return job.(*fileload.FileJob)
}

func materializeToS3Job(job gpss.Job) *s3load.S3Job {
	return job.(*s3load.S3Job)
}

func materializeToRabbitMQJob(job gpss.Job) *common2.ForeignSourceGreenplumTargetJob {
	return job.(*common2.ForeignSourceGreenplumTargetJob)
}

func kafkaToJobInfoPB(job gpss.Job) (pbInfo *api.JobInfo, err error) {
	kj := materializeToKafkaJob(job)
	return kj.PBInfo()
}

func fileToJobInfoPB(job gpss.Job) (pbInfo *api.JobInfo, err error) {
	fj := materializeToFileJob(job)
	return fj.PBInfo()
}

func s3ToJobInfoPB(job gpss.Job) (pbInfo *api.JobInfo, err error) {
	fj := materializeToS3Job(job)
	return fj.PBInfo()
}

func rabbitmqToJobInfoPB(job gpss.Job) (pbInfo *api.JobInfo, err error) {
	fj := materializeToRabbitMQJob(job)
	return fj.PBInfo()
}

func simpleJobToJobInfoPB(job *gpss.SimpleJob) (pbInfo *api.JobInfo, err error) {
	v3, err := parse.OmniParseToV3(job.GetInfo().Yaml)
	if err != nil {
		return nil, err
	}
	v3.ClearGreenplumPassword()
	yaml, err := v3.Yaml()
	if err != nil {
		return nil, err
	}

	code, ok := statusMapping[gpss.JobStatus(job.Status)]
	if !ok {
		return nil, errJobStatusMap
	}
	//nolint:staticcheck
	updateTime, err := ptypes.TimestampProto(time.UnixMilli(job.StatusUpdateTime))
	if nil != err {
		return nil, err
	}
	return &api.JobInfo{
		Id:   job.GetInfo().ID,
		Name: job.GetInfo().Name,
		Status: &api.JobStatus{
			Code: code,
			Time: updateTime,
			Msg:  job.Message,
		},
		YamlContent: string(yaml),
	}, nil
}

func toStatusPB(sd gpss.StatusDesc) (*api.JobStatus, error) {
	code, ok := statusMapping[sd.Status]
	if !ok {
		return nil, errJobStatusMap
	}
	//nolint:staticcheck
	t, err := ptypes.TimestampProto(sd.UpdatedAt)
	if nil != err {
		return nil, err
	}
	return &api.JobStatus{
		Code: code,
		Time: t,
		Msg:  sd.Msg,
	}, nil
}

func eventToMonitorResponse(e event.StatusEvent) (resp *api.MonitorJobResponse, err error) {
	sd := gpss.StatusDesc{
		Status:    e.To,
		UpdatedAt: e.GetTime(),
		Msg:       e.Message,
	}
	status, err := toStatusPB(sd)
	if nil != err {
		return nil, err
	}
	info := &api.JobInfo{
		Id:                e.JobID,
		Name:              e.JobName,
		Status:            status,
		YamlContent:       string(e.JobYaml), // todo erasure password ?
		TotalAffectedRows: e.TotalAffectedRows,
		TotalRejectedRows: e.TotalRejectedRows,
	}
	resp = &api.MonitorJobResponse{JobInfos: []*api.JobInfo{info}}
	return
}

// batch get name or id from pb
func batchPBToJobNameOrID(list []*api.JobIdentifier) (jobNameOrIDList []string) {
	jobNameOrIDList = make([]string, len(list))
	for i, l := range list {
		jobNameOrIDList[i] = pbToJobNameOrID(l)
	}
	return
}

// get name or id from pb
func pbToJobNameOrID(identifier *api.JobIdentifier) (jobNameOrID string) {
	jobNameOrID = identifier.GetJobName()
	if "" == jobNameOrID {
		jobNameOrID = identifier.GetJobId()
	}
	return
}

func pbToInitJobOptions(request *api.StartJobRequest) interface{} {
	if nil == common.GetExtraOption(request) {
		return nil
	}
	// get kafka options
	opts := &gpss.JobInitOptions{
		QuitAtEOF: common.GetQeofFromStartRequest(request),
	}
	opts.OffsetType, opts.OffsetValue = common.GetOffsetFromStartRequest(request)
	opts.SkipExplain = common.GetSkipExplain(request)
	return opts
}

// to proto StartJobResponse
// if the err is ErrJobNotFound, there won't be Job name or id inside reponse
func toStartJobResponsePB(info gpss.JobInfo, err error) *api.StartJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &api.StartJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

// to proto StopJobResponse
// if the err is ErrJobNotFound, there won't be Job name or id inside reponse
func toStopJobResponsePB(info gpss.JobInfo, err error) *api.StopJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &api.StopJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

func toRemoveJobResponsePB(info gpss.JobInfo, err error) *api.RemoveJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &api.RemoveJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

func toSuccessAndFailList(info gpss.JobInfo, err error) (sList, fList []*api.JobResponse) {
	sList = make([]*api.JobResponse, 0)
	fList = make([]*api.JobResponse, 0)
	var s, f *api.JobResponse
	if nil != err {
		// set faild reason
		f = &api.JobResponse{
			FailedReason: err.Error(),
			JobName:      info.Name,
			JobId:        info.ID,
		}
		fList = append(fList, f)
	} else {
		// set success response
		s = &api.JobResponse{
			JobName: info.Name,
			JobId:   info.ID,
		}
		sList = append(sList, s)
	}
	return
}

func newStartJobRequest(id string, options *api.ExtraOption) *api.StartJobRequest {
	identifier := &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: id}}
	return &api.StartJobRequest{
		JobIdentifier: identifier,
		ExtraOption:   options,
	}
}

func newStartAllJobRequest(options *api.ExtraOption) *api.StartAllJobRequest {
	return &api.StartAllJobRequest{
		ExtraOption: options,
	}
}

func newStopAllJobRequest() *api.StopAllJobRequest {
	return &api.StopAllJobRequest{}
}

func newRemoveAllJobRequest() *api.RemoveAllJobRequest {
	return &api.RemoveAllJobRequest{}
}

func newStopJobRequest(id string) *api.StopJobRequest {
	identifier := &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: id}}
	return &api.StopJobRequest{
		JobIdentifier: identifier,
	}
}

func newRemoveJobRequest(id string) *api.RemoveJobRequest {
	identifier := &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: id}}
	return &api.RemoveJobRequest{
		JobIdentifier: identifier,
	}
}
