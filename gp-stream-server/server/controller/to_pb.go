package controller

import (
	"github.com/golang/protobuf/ptypes"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/manager"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

var statusMapping = map[gpss.JobStatus]jobapi.JobStatusCode{
	gpss.JobStatusUnspecified: jobapi.JobStatusCode_JOB_UNSPECIFIED,
	gpss.JobStatusSubmitted:   jobapi.JobStatusCode_JOB_STOPPED,
	gpss.JobStatusStopped:     jobapi.JobStatusCode_JOB_STOPPED,
	gpss.JobStatusRunning:     jobapi.JobStatusCode_JOB_RUNNING,
	gpss.JobStatusError:       jobapi.JobStatusCode_JOB_ERROR,
}

var errJobStatusMap = errors.New("job status mapping failed")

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

//  convert BatchResponse to SuccessJobs and FailedReason
func batchRespToJobResponse(batchResp manager.BatchOperationResponse) (successList, failList []*jobapi.JobResponse) {
	sList, fList := batchResp.GetList()
	successList = fillJobResponseList(sList)
	failList = fillJobResponseList(fList)
	return
}

func fillJobResponseList(list []manager.OperationResponse) []*jobapi.JobResponse {
	respList := make([]*jobapi.JobResponse, len(list))
	for i, item := range list {
		info, errMsg := item.GetAll()
		jobResponse := &jobapi.JobResponse{
			JobId:        info.ID,
			JobName:      info.Name,
			FailedReason: errMsg,
		}
		respList[i] = jobResponse
	}
	return respList
}

func batchToJobInfoPB(list []manager.ListResponse) (pbInfos []*jobapi.JobInfo, err error) {
	pbInfos = make([]*jobapi.JobInfo, len(list))
	for i, l := range list {
		pbInfo, err := toJobInfoPB(l)
		if nil != err {
			return nil, err
		}
		pbInfos[i] = pbInfo
	}
	return
}

// convert manager.ListResponse to jobapi.JobInfo
func toJobInfoPB(list manager.ListResponse) (pbInfo *jobapi.JobInfo, err error) {
	job, statusDesc := list.GetAll()
	switch {
	case nil == job:
		err = gpss.ErrUnkonwJobType
	case isKafkaJob(job):
		pbInfo, err = kafkaToJobInfoPB(job)
	case isFileJob(job):
		pbInfo, err = fileToJobInfoPB(job)
	default:
		err = gpss.ErrUnkonwJobType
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

func isKafkaJob(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeKafka
}

func isFileJob(job gpss.Job) bool {
	return job.GetInfo().Type == gpss.JobTypeFile
}

func materializeToKafkaJob(job gpss.Job) *kafkaload.KafkaJob {
	return job.(*kafkaload.KafkaJob)
}

func materializeToFileJob(job gpss.Job) *fileload.FileJob {
	return job.(*fileload.FileJob)
}

func kafkaToJobInfoPB(job gpss.Job) (pbInfo *jobapi.JobInfo, err error) {
	kj := materializeToKafkaJob(job)
	return kj.PBInfo()
}

func fileToJobInfoPB(job gpss.Job) (pbInfo *jobapi.JobInfo, err error) {
	fj := materializeToFileJob(job)
	return fj.PBInfo()
}

func toStatusPB(sd manager.StatusDesc) (*jobapi.JobStatus, error) {
	code, ok := statusMapping[sd.Status]
	if !ok {
		return nil, errJobStatusMap
	}
	t, err := ptypes.TimestampProto(sd.UpdatedAt)
	if nil != err {
		return nil, err
	}
	return &jobapi.JobStatus{
		Code: code,
		Time: t,
		Msg:  sd.Msg,
	}, nil
}

// batch get name or id from pb
func batchPBToJobNameOrID(list []*jobapi.JobIdentifier) (jobNameOrIDList []string) {
	jobNameOrIDList = make([]string, len(list))
	for i, l := range list {
		jobNameOrIDList[i] = pbToJobNameOrID(l)
	}
	return
}

// get name or id from pb
func pbToJobNameOrID(identifier *jobapi.JobIdentifier) (jobNameOrID string) {
	jobNameOrID = identifier.GetJobName()
	if "" == jobNameOrID {
		jobNameOrID = identifier.GetJobId()
	}
	return
}

func pbToInitJobOptions(request *jobapi.StartJobRequest) interface{} {
	if nil == common.GetExtraOptionKafka(request) {
		return nil
	}
	// get kafka options
	opts := &kafkaload.JobInitOptions{
		QuitAtEOF: common.GetQeofFromStartRequest(request),
	}
	opts.OffsetType, opts.OffsetValue = common.GetOffsetFromStartRequest(request)
	return opts
}

// to proto StartJobResponse
// if the err is ErrJobNotFound, there won't be Job name or id inside reponse
func toStartJobResponsePB(info gpss.JobInfo, err error) *jobapi.StartJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &jobapi.StartJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

// to proto StopJobResponse
// if the err is ErrJobNotFound, there won't be Job name or id inside reponse
func toStopJobResponsePB(info gpss.JobInfo, err error) *jobapi.StopJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &jobapi.StopJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

func toRemoveJobResponsePB(info gpss.JobInfo, err error) *jobapi.RemoveJobResponse {
	sList, fList := toSuccessAndFailList(info, err)
	return &jobapi.RemoveJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
}

func toSuccessAndFailList(info gpss.JobInfo, err error) (sList, fList []*jobapi.JobResponse) {
	sList = make([]*jobapi.JobResponse, 0)
	fList = make([]*jobapi.JobResponse, 0)
	var s, f *jobapi.JobResponse
	if nil != err {
		// set faild reason
		f = &jobapi.JobResponse{
			FailedReason: err.Error(),
			JobName:      info.Name,
			JobId:        info.ID,
		}
		fList = append(fList, f)
	} else {
		// set success response
		s = &jobapi.JobResponse{
			JobName: info.Name,
			JobId:   info.ID,
		}
		sList = append(sList, s)
	}
	return
}

func newStartJobRequest(id string, options *jobapi.ExtraOption) *jobapi.StartJobRequest {
	identifier := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: id}}
	return &jobapi.StartJobRequest{
		JobIdentifier: identifier,
		ExtraOption:   options,
	}
}

func newStartAllJobRequest(options *jobapi.ExtraOption) *jobapi.StartAllJobRequest {
	return &jobapi.StartAllJobRequest{
		ExtraOption: options,
	}
}

func newStopAllJobRequest() *jobapi.StopAllJobRequest {
	return &jobapi.StopAllJobRequest{}
}

func newRemoveAllJobRequest() *jobapi.RemoveAllJobRequest {
	return &jobapi.RemoveAllJobRequest{}
}

func newStopJobRequest(id string) *jobapi.StopJobRequest {
	identifier := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: id}}
	return &jobapi.StopJobRequest{
		JobIdentifier: identifier,
	}
}

func newRemoveJobRequest(id string) *jobapi.RemoveJobRequest {
	identifier := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: id}}
	return &jobapi.RemoveJobRequest{
		JobIdentifier: identifier,
	}
}
