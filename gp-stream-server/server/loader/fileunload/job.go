package fileunload

import (
	"errors"
	gpss "github.com/pivotal/gp-stream-server"
	gc "github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
)

var _ common.ForeignTargetJob = (*ForeignTargetFileJob)(nil)

const (
	externalTablePrefix = "gpfileunload"
)

type ForeignTargetFileJob struct {
	services.JobLogger

	jobConfig *fileconfig.ForeignTargetJobConfig
	info      *gpss.JobInfo
}

func (job *ForeignTargetFileJob) GetDatabaseConnectionConfig() shared.GreenplumConnection {
	return job.jobConfig.DBConnection
}

func (job *ForeignTargetFileJob) GetConfigKey() string {
	return job.jobConfig.GetConfigKey()
}

func (job *ForeignTargetFileJob) GetExternalTablePrefix() string {
	return externalTablePrefix
}

func (job *ForeignTargetFileJob) GetConfigCommonContainer() shared.ConfigCommonContainer {
	return job.jobConfig
}

func (job *ForeignTargetFileJob) InitTargetWriter() (common.TargetWriter, error) {
	multiTargetWriter := common.NewMultiTargetWriter()
	multiTargetWriter.SetLogger(job)
	outputs := job.jobConfig.Outputs
	for _, output := range outputs {
		fileTargetWriter := NewFileWriter(output.Target.URL)
		fileTargetWriter.SetLogger(job)
		var tupleFormatter common.TupleFormatter
		switch t := output.Content.(type) {
		case *shared.JSONTargetDataFormat:
			tupleFormatter = common.NewTupleFormatterJson(t)
		case *shared.CSVTargetDataFormat:
			tupleFormatter = common.NewTupleFormatterCSV(t)
		default:
			return nil, errors.New("unsupported target data format")
		}
		fileTargetWriter.SetTupleFormatter(tupleFormatter)
		multiTargetWriter.AddTargetWriter(fileTargetWriter)
	}
	if err := multiTargetWriter.Init(); err != nil {
		return nil, err
	}
	return multiTargetWriter, nil
}

func (job *ForeignTargetFileJob) GetBatchCommitOptions() shared.ConfigCommit {
	return job.jobConfig.Commit
}

func (job *ForeignTargetFileJob) SetJobLogger(logger gpss.Logger) {
	job.SetLogger(logger)
	job.SetLoggerJobId(job.info.ID)
}

type JobOptions struct {
	Config *fileconfig.ForeignTargetJobConfig
	// job info
	Id   string
	Name string
	Yaml []byte
}

func NewJobInfo(options *JobOptions) (info *gpss.JobInfo) {
	// set name and id
	var (
		id   = options.Id
		name = options.Name
	)
	if id == "" {
		id = options.Config.GetConfigKey()
	}
	if name == "" {
		name = id
	}
	schedule := options.Config.Schedule
	al := options.Config.Alert
	info = &gpss.JobInfo{
		Type:                    gpss.JobTypeForeignTargetFile,
		Name:                    name,
		ID:                      id,
		Yaml:                    options.Yaml,
		MaxRetries:              schedule.MaxRetries,
		RetryInterval:           schedule.GetRetryInterval(),
		RunningDuration:         schedule.GetRunningDuration(),
		AutoStopRestartInterval: schedule.GetAutoStopRestartInterval(),
		MaxRestartTimes:         schedule.GetMaxRestartTimes(),
		QuitAtEOFAfter:          schedule.GetQuitAtEOFAfter(),
		Command:                 al.GetAlertCommand(),
		Workdir:                 al.GetAlertWorkdir(),
		Timeout:                 al.GetAlertTimeout(),
	}
	return
}

func NewJob(options *JobOptions, serverConfig *gc.Config, gpfdistServer gpfdist.Server) (job *common.GreenplumSourceForeignTargetJob, err error) {
	info := NewJobInfo(options)
	delegated := &ForeignTargetFileJob{
		jobConfig: options.Config,
		info:      info,
	}
	job = common.NewGPSourceJob(info, serverConfig, gpfdistServer, delegated)
	return
}
