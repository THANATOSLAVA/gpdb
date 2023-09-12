package controller

import (
	"context"
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/listener"
	"github.com/pivotal/gp-stream-server/manager"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	lc "github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/server/loader/fileunload"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	rabbitmqload "github.com/pivotal/gp-stream-server/server/loader/rabbitmq"
	"github.com/pivotal/gp-stream-server/server/loader/s3load"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pivotal/gp-stream-server/version"
	"github.com/pkg/errors"
)

var (
	errPasswordIsEmpty       = errors.New("password is empty")
	errHashInShadowIsEmpty   = errors.New("hash string in shadow is empty")
	errRawYamlContentIsEmpty = errors.New("raw yaml content is empty")
	errBuildJob              = errors.New("build job instance failed, check the config")
	errUnshadowPassword      = errors.New("fail to unshadow password")
)

// JobServer serves the gpkafka RPC call
type JobServer struct {
	jm            manager.ManageInterface
	jobStore      gpss.JobStoreService
	gpfdistServer gpfdist.Server
	conf          *common.Config
	intelligencer gpss.IntelligenceService
	notifier      *listener.Notifier

	// internal used for tests
	getNotiFunc   func() <-chan event.StatusEvent
	closeNotiFunc func(<-chan event.StatusEvent)
}

// NewJobServer return a job server.
func NewJobServer(options *JobServerOptions) (js *JobServer, err error) {
	gpss.Glogger.Infof("gpss version: %s", version.Version)
	v, str := kafka.LibraryVersion()
	gpss.Glogger.Infof("librdkafka version: %s(%x)", str, v)
	js = &JobServer{
		jobStore:      options.JobStore,
		conf:          options.ServerConfig,
		intelligencer: options.Ins,
		jm:            options.JobManager,
		notifier:      options.Notifier,
	}
	js.getNotiFunc = js.notifier.Fork
	js.closeNotiFunc = js.notifier.Unfork
	return js, nil
}

// JobServerOptions is options of job server
type JobServerOptions struct {
	ServerConfig *common.Config
	Ins          gpss.IntelligenceService
	JobStore     gpss.JobStoreService
	JobManager   manager.ManageInterface
	Notifier     *listener.Notifier
}

// createJobFromYaml generate a gpss.Job from yaml content
func (s *JobServer) createJobFromYaml(content string, name string) (gpss.Job, error) {
	if rc, ok := parse.OmniParseToS3([]byte(content)); ok {
		if j, err := s.newForeignSourceS3Job(name, rc, []byte(content)); nil == err {
			return j, err
		}
	}
	config, err := parse.OmniParseToJobConfig([]byte(content))
	if err != nil {
		return nil, err
	}
	if err = s.checkAndReset(config); nil != err {
		return nil, err
	}
	var j gpss.Job
	if j, err = s.newJobImplementationByConfig(name, config); nil != err {
		return nil, err
	}
	return j, err
}

// SubmitJob submits a job by config.yaml content
// enable config V1/V2 and new style config
func (s *JobServer) SubmitJob(ctx context.Context, request *api.SubmitJobRequest) (resp *api.SubmitJobResponse, err error) {
	defer func() {
		if nil == err {
			gpss.Glogger.Infof("submit successfully, job name %v", request.JobName)
			return
		}
		err = util.ErrWrapf(err, "SubmitJob failed")
	}()
	content := request.GetYamlContent()
	if 0 == len(content) {
		return nil, errRawYamlContentIsEmpty
	}
	name := request.GetJobName()
	j, err := s.createJobFromYaml(content, name)
	if err != nil {
		return nil, err
	}
	return s.submitJob(ctx, j)
}

// SubmitJobByConfig is the final function to submit a job by kafka/file config directly.
// there are also some config in SubmitJobRequest
func (s *JobServer) SubmitJobByConfig(ctx context.Context, conf *jobconfig.JobConfig, jobName string) (resp *api.SubmitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "SubmitJobByConfig failed") }()
	if err = s.checkAndReset(conf); nil != err {
		return nil, err
	}
	var j gpss.Job
	if j, err = s.newJobImplementationByConfig(jobName, conf); nil != err {
		// new Job implementation
		return nil, err
	}
	return s.submitJob(ctx, j)
}

func (s *JobServer) submitJob(ctx context.Context, j gpss.Job) (resp *api.SubmitJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "submitJob failed") }()
	conflictJobName, err := s.jm.Upsert(ctx, j)
	if err != nil {
		if manager.ErrJobWithSameIDRunning == err {
			err = util.ErrWrap(err, common.FormatConflictingJobErr(j.GetInfo().ID))
		}
		return nil, err
	}
	info := j.GetInfo()
	resp = &api.SubmitJobResponse{
		JobName: info.Name,
		JobId:   info.ID,
	}
	if "" != conflictJobName {
		resp.Message = fmt.Sprintf("found job %v, and its configuration is updated successfully", conflictJobName)
	}
	return resp, nil
}

// StartJob starts a job
func (s *JobServer) StartJob(ctx context.Context, request *api.StartJobRequest) (startJobResponse *api.StartJobResponse, err error) {
	nameOrID := pbToJobNameOrID(request.GetJobIdentifier())
	defer func() {
		err = util.ErrWrapf(err, "StartJob rpc failed")
	}()
	options := pbToInitJobOptions(request)
	info, gotErr := s.jm.Start(ctx, nameOrID, options)
	startJobResponse = toStartJobResponsePB(info, gotErr)
	// the return err should be nil if it's job err
	return startJobResponse, nil
}

// StartAllJobs start all jobs.
// why does StartAllJobs need  extra options?
func (s *JobServer) StartAllJobs(ctx context.Context, request *api.StartAllJobRequest) (resp *api.StartJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "StartAllJobs rpc failed") }()
	batchResp := s.jm.StartAll(ctx)
	sList, fList := batchRespToJobResponse(batchResp)
	resp = &api.StartJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
	return resp, nil
}

// ListJobs list jobs's information.
// List jobs in JobIdentifiers slice,
// if JobIdentifiers is empty, return all jobs.
// TODO: design JobInfo for all jobs. ForeignSourceRabbitMQ jobs are not suitable.
func (s *JobServer) ListJobs(ctx context.Context, request *api.ListJobRequest) (resp *api.ListJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "ListJobs failed") }()
	var infos []*api.JobInfo
	var list []gpss.ListResponse
	ids := request.JobIdentifiers
	if 0 == len(ids) {
		list, err = s.jm.ListBatch(ctx)
	} else {
		nameOrIDList := batchPBToJobNameOrID(ids)
		list, err = s.jm.ListBatch(ctx, nameOrIDList...)
	}
	if nil != err {
		return nil, err
	}
	infos, err = batchToJobInfoPB(list)
	if nil != err {
		return nil, err
	}
	resp = &api.ListJobResponse{
		JobInfos: infos,
	}
	return resp, nil
}

// StopJob stops a job.
// It will return response with failed reason if the job's status is not stopped.
func (s *JobServer) StopJob(ctx context.Context, request *api.StopJobRequest) (resp *api.StopJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "StopJob rpc failed") }()
	nameOrID := pbToJobNameOrID(request.GetJobIdentifier())
	info, e := s.jm.Stop(ctx, nameOrID)
	resp = toStopJobResponsePB(info, e)
	return resp, nil
}

// StopAllJobs stops all jobs.
// It will return an error if the job's status is not stopped.
func (s *JobServer) StopAllJobs(ctx context.Context, request *api.StopAllJobRequest) (resp *api.StopJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "StopAllJobs rpc failed") }()
	batchResp := s.jm.StopAll(ctx)
	sList, fList := batchRespToJobResponse(batchResp)
	resp = &api.StopJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
	return resp, nil
}

// RemoveJob removes a job from job server. The job must not be in running state.
func (s *JobServer) RemoveJob(ctx context.Context, request *api.RemoveJobRequest) (resp *api.RemoveJobResponse, err error) {
	defer func() { err = util.ErrWrapf(err, "Remove rpc failed") }()
	nameOrID := pbToJobNameOrID(request.GetJobIdentifier())
	info, err := s.jm.Delete(ctx, nameOrID)
	resp = toRemoveJobResponsePB(info, err)
	return
}

// RemoveAllJobs removes all jobs except the running jobs.
func (s *JobServer) RemoveAllJobs(ctx context.Context, req *api.RemoveAllJobRequest) (*api.RemoveJobResponse, error) {
	batchResp := s.jm.DeleteAll(ctx)
	sList, fList := batchRespToJobResponse(batchResp)
	resp := &api.RemoveJobResponse{
		SuccessJobs: sList,
		FailedJobs:  fList,
	}
	return resp, nil
}

func (s *JobServer) checkAndReset(jobConfig *jobconfig.JobConfig) (err error) {
	defer func() { err = util.ErrWrapf(err, "checkAndReset failed") }()
	connection := jobConfig.GetGreenplumConnection()
	if connection != nil {
		err = s.resetDBPasswordIfShadowed(connection)
	}
	if jobConfig.IsForeignSourceKafka() {
		properties := jobConfig.ForeignSourceKafka.Properties
		if saslPassword, ok := properties["sasl.password"]; ok {
			newPwd := ""
			newPwd, err = s.resetPasswordIfShadowed(saslPassword)
			if err == nil && saslPassword != newPwd {
				properties["sasl.password"] = newPwd
			}
		}
	}
	return
}

func (s *JobServer) resetPasswordIfShadowed(pwd string) (newPwd string, err error) {
	if !shared.IsPasswordShadowed(pwd) {
		return pwd, nil
	}

	if pwd = shared.GetPassword(pwd); len(pwd) == 0 {
		err = errHashInShadowIsEmpty
		return
	}
	key := s.conf.GetShadowKey()
	kt := gpss.NewKeyText(key, pwd)
	ctx := context.Background()
	newPwd, err = s.unshadow(ctx, kt)
	if err != nil {
		err = util.ErrWrap(err, errUnshadowPassword.Error())
	}

	return
}

func (s *JobServer) resetDBPasswordIfShadowed(dbconf *shared.GreenplumConnection) (err error) {
	newPwd, err := s.resetPasswordIfShadowed(dbconf.Password)
	if err == nil && newPwd != dbconf.Password {
		dbconf.SetPassword(newPwd)
	}
	return
}

// shadow shadows the password using key.
func (s *JobServer) shadow(ctx context.Context, kt *gpss.KeyText) (hash string, err error) {
	if 0 == len(kt.GetText()) {
		err = errPasswordIsEmpty
		return
	}
	hash, err = s.intelligencer.Encrypt(ctx, kt)
	return
}

// unshadowed decrypts the password using key.
func (s *JobServer) unshadow(ctx context.Context, kt *gpss.KeyText) (password string, err error) {
	if 0 == len(kt.GetText()) {
		err = errHashInShadowIsEmpty
		return
	}
	password, err = s.intelligencer.Decrypt(ctx, kt)
	return
}

// Resume resumes all stored jobs. It is supposed to be called before gpss starts serving.
// Errors won't stop the resuming process. Instead, it continues to resume the next job in the store.
func (s *JobServer) resume(ctx context.Context) {
	result, err := s.jobStore.List(ctx)
	if err != nil {
		gpss.Glogger.Errorf("Failed to list stored jobs. %v", err)
		return
	}
	if len(result.Entities) == 0 {
		gpss.Glogger.Info("'JobStore' is empty. No job will be resumed.")
	} else {
		gpss.Glogger.Info("Start resuming jobs...")
	}
	for _, entity := range result.Entities {
		var started bool
		var submitResp *api.SubmitJobResponse
		if len(entity.YmlContent) == 0 {
			gpss.Glogger.Errorf("Failed to resume job '%s': invalid config.", entity.ID)
			continue
		}
		req := &api.SubmitJobRequest{
			YamlContent: string(entity.YmlContent),
			JobName:     entity.Name,
		}
		submitResp, err := s.SubmitJob(ctx, req)
		if err != nil {
			gpss.Glogger.Errorf("Failed to submit stored job '%s', %v", entity.ID, err)
			continue
		}
		statusCode := gpss.JobStatus(entity.StatusCode)
		if statusCode == gpss.JobStatusRunning || statusCode == gpss.JobStatusError {
			_, err := s.jm.Start(ctx, entity.ID, nil)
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

func (s *JobServer) newJobImplementationByConfig(name string, conf *jobconfig.JobConfig) (j gpss.Job, err error) {
	switch {
	case conf.IsForeignSourceKafka():
		j, err = s.newForeignSourceKafkaJob(name, conf)
	case conf.IsForeignSourceFile():
		j, err = s.newForeignSourceFileJob(name, conf)
	case conf.IsForeignSourceRabbitMQ():
		j, err = s.newForeignSourceRabbitMQJob(name, conf)
	case conf.IsForeignTargetFile():
		j, err = s.newForeignTargetFileJob(name, conf)
	default:
		err = errBuildJob
	}
	return
}

func (s *JobServer) newKafkaJobOptions(name string, conf *jobconfig.JobConfig, dbconn db.GPDBConnection) *kafkaload.JobOptions {
	return &kafkaload.JobOptions{
		Config:        conf.ForeignSourceKafka,
		ServerConfig:  s.conf,
		GpfdistServer: s.gpfdistServer,
		Name:          name,
		Yaml:          conf.GetYamlContent(),
		DB:            dbconn,
	}
}

// return a foreign source kafka job implementation.
func (s *JobServer) newForeignSourceKafkaJob(name string, conf *jobconfig.JobConfig) (kjob *kafkaload.KafkaJob, err error) {
	jobOptions := s.newKafkaJobOptions(name, conf, nil)
	kjob, err = kafkaload.NewJob(jobOptions)
	return
}

// return a foreign source file job implementation.
func (s *JobServer) newForeignSourceFileJob(name string, conf *jobconfig.JobConfig) (fjob *fileload.FileJob, err error) {
	jobOptions := &fileload.JobOptions{
		Config:        conf.ForeignSourceFile,
		ServerConfig:  s.conf,
		GpfdistServer: s.gpfdistServer,
		Name:          name,
		Yaml:          conf.GetYamlContent(),
	}
	fjob, err = fileload.NewJob(jobOptions)
	return
}

// return a foreign source s3 job implementation.
func (s *JobServer) newForeignSourceS3Job(name string, conf *s3config.Config, yaml []byte) (s3job *s3load.S3Job, err error) {
	jobOptions := &s3load.JobOptions{
		Config:        conf,
		ServerConfig:  s.conf,
		GpfdistServer: s.gpfdistServer,
		Name:          name,
		Yaml:          yaml,
	}
	s3job, err = s3load.NewJob(jobOptions)
	return
}

// return a foreign source rabbitmq job implementation.
func (s *JobServer) newForeignSourceRabbitMQJob(name string, conf *jobconfig.JobConfig) (j *lc.ForeignSourceGreenplumTargetJob, err error) {
	config := conf.ForeignSourceRabbitMQ
	options := &rabbitmqload.JobOptions{
		Config: config,
		Name:   name,
		Yaml:   conf.GetYamlContent(),
	}
	if config.Source.Queue != "" {
		j, err = rabbitmqload.NewQueueJob(options, s.conf, s.gpfdistServer)
		return
	}
	if config.Source.Stream != "" {
		j, err = rabbitmqload.NewStreamJob(options, s.conf, s.gpfdistServer)
		return
	}
	return
}

// return a foreign target file job implementation.
func (s *JobServer) newForeignTargetFileJob(name string, conf *jobconfig.JobConfig) (fjob *lc.GreenplumSourceForeignTargetJob, err error) {
	config := conf.ForeignTargetFile
	options := &fileunload.JobOptions{
		Config: config,
		Name:   name,
		Yaml:   conf.GetYamlContent(),
	}
	fjob, err = fileunload.NewJob(options, s.conf, s.gpfdistServer)
	return
}

// Dryrun returns an approximately sql that a job will execute when it starts.
func (s *JobServer) Dryrun(req *api.DryrunRequest, stream api.JobService_DryrunServer) (err error) {
	content := req.GetYamlContent()
	if 0 == len(content) {
		return errRawYamlContentIsEmpty
	}

	j, err := s.createJobFromYaml(content, req.GetJobName())
	if err != nil {
		return err
	}
	return j.DryRun(req, stream)
}

// MonitorJob monitors jobs continuously
func (s *JobServer) MonitorJob(req *api.MonitorJobRequest, server api.Public_MonitorJobServer) (err error) {
	// stream will return to client all the job's info at the first response
	// and return to client when there were any jobs' status change
	// stream = all-job-send + send-when-change
	notiCh := s.getNotiFunc()
	defer s.closeNotiFunc(notiCh)

	// all-job-send
	list, err := s.jm.ListBatch(context.Background())
	if err != nil {
		return err
	}
	infos, err := batchToJobInfoPB(list)
	if nil != err {
		return err
	}
	resp := &api.MonitorJobResponse{JobInfos: infos}
	if err = server.Send(resp); nil != err {
		return err
	}

	// send-when-change
	for e := range notiCh {
		resp, err := eventToMonitorResponse(e)
		if nil != err {
			gpss.Glogger.Errorf("Monitor eventToMonitorResponset failed, err: %v", err)
			return err
		}
		if err = server.Send(resp); nil != err {
			return err
		}
	}
	return
}
