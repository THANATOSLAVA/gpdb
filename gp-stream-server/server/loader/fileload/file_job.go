package fileload

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
)

const gpfilePrefix = "gpfileload"

// FileJob loads data from local files.
type FileJob struct {
	id string

	ctx   context.Context
	abort func()
	g     sync.WaitGroup
	lock  sync.Mutex

	status     job.Status
	statuslock sync.Mutex

	config     *fileconfig.Config
	loadengine engine.LoadEngine
	dbconn     db.GPDBConnection

	reader *FileReader

	fm             flow.FlowManager
	gpfdistAddress string
}

// NewFileJob contructs a FileJob object.
func NewFileJob(config *fileconfig.Config, address string, fm flow.FlowManager, id string) (fj *FileJob, err error) {
	ctx, abort := context.WithCancel(context.Background())
	j := &FileJob{
		fm:     fm,
		id:     id,
		config: config,
		ctx:    ctx,
		abort:  abort,

		gpfdistAddress: address,
	}
	j.setStatus(job.JobStopped, "")
	fj = j
	return
}

// ID returns job id.
func (fj *FileJob) ID() string {
	return fj.id
}

// GetUniqueKey returns unique job id.
func (fj *FileJob) GetUniqueKey() string {
	return fj.config.GetConfigKey()
}

// GetInfo gets job info.
func (fj *FileJob) GetInfo() job.Info {
	config := fj.config
	return job.Info{
		ID:       fj.id,
		Host:     config.DBConnection.Host,
		Port:     int32(config.DBConnection.Port),
		User:     config.DBConnection.User,
		Database: config.DBConnection.Database,
		Schema:   config.File.Output.Schema,
		Table:    config.File.Output.Table,
		Filter:   config.File.Input.Filter,

		// TODO: Fill Topic with file url
		Topic: config.File.Source.Url,

		Status: &fj.status,
	}
}

// GetStatus gets current status.
func (fj *FileJob) GetStatus() job.Status {
	return fj.getStatus()
}

// Init setups db engine and file reader, job is then ready to start.
func (fj *FileJob) Init(opt interface{}) (err error) {
	fj.lock.Lock()
	defer fj.lock.Unlock()
	fj.g.Add(1)
	config := fj.config
	var jobFormat format.Format
	jobFormat, err = format.NewFormat(&config.File.Input.Option)
	if err != nil {
		return
	}

	conn, err := db.OpenDBConn(config.DBConnection.Database, config.DBConnection.User, config.DBConnection.Password, config.DBConnection.Host, config.DBConnection.Port)
	if err != nil {
		return
	}
	if err = conn.CreateExtension("gpss"); nil != err {
		return
	}
	fj.dbconn = conn

	loadengine, err := ext.NewExternalTableEngine(conn, &config.File,
		&ext.ExternalTableEngineConfig{
			GpfdistAddress: fj.gpfdistAddress,
			Prefix:         gpfilePrefix,
			Format:         jobFormat,

			// TODO: set NoReuse according to opt?
			NoReuse: true,
		})
	if err != nil {
		return
	}
	err = loadengine.Check()
	if err != nil {
		return
	}
	fj.loadengine = loadengine
	flow := flow.NewChannel()
	flow.Open()
	fj.fm.AddFlow(gpfilePrefix, loadengine.GetEngineUniqueID(), flow)

	fj.reader, err = NewFileReader(fj.id, config, jobFormat, flow)
	return
}

// Cleanup release all resources, set error status if msg is not empty.
func (fj *FileJob) Cleanup(msg string) {
	if fj.dbconn != nil {
		fj.dbconn.Close()
		fj.dbconn = nil
	}
	if fj.reader != nil {
		fj.reader.Close()
		fj.reader = nil
	}

	if msg != "" {
		fj.setStatus(job.JobError, msg)
	}

	fj.g.Done()
}

func (fj *FileJob) clean(jobStopCallback job.StopCallback) (err error) {
	if fj.status.Code == job.JobError {
		fj.reader.Close()
	}

	err = fj.loadengine.Clean()
	if err != nil {
		return
	}

	//close db connection
	if fj.dbconn != nil {
		err = fj.dbconn.Close()
	}
	return
}

// Start executes loading SQL.
func (fj *FileJob) Start(cb job.StopCallback) {
	var err error
	var startTime, endTime string
	var inserted, rejected int64

	defer func() {
		if err != nil {
			fj.reader.Close()
			fj.loadengine.Rollback()
			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = fj.dbconn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := exttable.GetErrorLogSQL(fj.loadengine.GetEngineUniqueID(), startTime, endTime)
			msg := err.Error() + fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			fj.setStatus(job.JobError, msg)
			gplog.Info("Job: %v with sql: %s runs error: %+v", fj.id, sql, err)
		}

		// Clean all resources
		fj.loadengine.Clean()
		if fj.dbconn != nil {
			err = fj.dbconn.Close()
		}

		cb.Stop(fj)
		fj.g.Done()
	}()
	err = fj.loadengine.Begin()
	if err != nil {
		return
	}

	startTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}

	fj.reader.Start(fj.ctx)
	inserted, err = fj.loadengine.Execute()
	if err != nil {
		return
	}
	endTime, err = fj.dbconn.GetDBTime()
	if err != nil {
		return
	}
	err = fj.loadengine.Commit()
	if err != nil {
		return
	}

	rejected, err = fj.loadengine.GetRejected(startTime, endTime)
	if err != nil {
		return
	}
	fj.setStatus(job.JobStopped, "")
	gplog.Info("Job %s finished, inserted %v, rejected %v\n", fj.id, inserted, rejected)
}

// Stop causes loading job to stop immediately.
func (fj *FileJob) Stop(int) job.Status {
	fj.lock.Lock()
	defer fj.lock.Unlock()

	fj.abort()
	fj.reader.Close()
	status := fj.Wait()
	if status.Code == job.JobError {
		gplog.Info("Job %s failed %s", fj.id, status.ErrMsg)
	}
	return status
}

// Wait blocks until job is finished or error.
func (fj *FileJob) Wait() job.Status {
	fj.g.Wait()
	return fj.status
}

func (fj *FileJob) setStatus(statusCode int, msg string) {
	fj.statuslock.Lock()
	defer fj.statuslock.Unlock()
	fj.status.Code = statusCode
	fj.status.ErrMsg = msg
	fj.status.ChangeTime = time.Now()
}

func (fj *FileJob) getStatus() job.Status {
	fj.statuslock.Lock()
	defer fj.statuslock.Unlock()
	return fj.status
}
