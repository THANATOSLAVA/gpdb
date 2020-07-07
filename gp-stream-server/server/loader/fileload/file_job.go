package fileload

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/pkg/errors"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/engine"
	"github.com/pivotal/gp-stream-server/server/engine/ext"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/exttable"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const gpfilePrefix = "gpfileload"

// FileJob loads data from local files.
type FileJob struct {
	name string

	g    sync.WaitGroup
	lock sync.Mutex

	config     *fileconfig.Config
	loadengine engine.LoadEngine
	dbconn     db.GPDBConnection

	reader *FileReader

	flowManager flow.FlowManager

	serverConfig *common.Config
}

// NewFileJob contructs a FileJob object.
func NewFileJob(config *fileconfig.Config, serverConfig *common.Config, fm flow.FlowManager, name string) (fj *FileJob, err error) {
	j := &FileJob{
		name:   name,
		config: config,

		flowManager: fm,

		serverConfig: serverConfig,
	}
	fj = j
	return
}

// ID returns job name.
func (fj *FileJob) GetName() string {
	return fj.name
}

// GetUniqueKey returns unique job id.
func (fj *FileJob) GetUniqueKey() string {
	return fj.config.GetConfigKey()
}

// GetInfo gets job info.
func (fj *FileJob) GetInfo() (info job.Info, err error) {
	defer func() { err = util.ErrWrap(err, "FileJob GetInfo failed") }()
	config := fj.config
	pb, err := common.JobConfig2SubmitJobRequest(jobconfig.NewJobConfig(nil, config))
	if nil != err {
		return
	}
	return job.Info{
		PB: &jobapi.JobInfo{
			Id:     fj.GetUniqueKey(),
			Name:   fj.name,
			Target: pb.Target,
			Source: pb.Source,
		},
	}, nil

}

// Init setups db engine and file reader, job is then ready to start.
func (fj *FileJob) Init(opt interface{}) (err error) {
	fj.lock.Lock()
	defer fj.lock.Unlock()

	defer func() {
		if err != nil {
			// Init failed, clean resrouces.
			if fj.dbconn != nil {
				fj.dbconn.Close()
				fj.dbconn = nil
			}
			if fj.reader != nil {
				fj.reader.Close()
				fj.reader = nil
			}
		} else {
			// Init success, job is ready to start
			fj.g.Add(1)
		}

	}()

	config := fj.config
	var jobFormat format.Container
	useMeta := config.Input.Meta != nil
	if useMeta {
		jobFormat, err = format.NewMultiFormatContainer(nil, config.Input.Content, config.Input.Meta)
	} else {
		jobFormat, err = format.NewSingleFormatContainer(config.Input.Content, 0)
	}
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
	if err = db.IsDoingRecover(conn); err != nil {
		return
	}
	fj.dbconn = conn

	engineConfig := &ext.ExternalTableEngineConfig{
		GpfdistAddress: fj.serverConfig.GpfdistAddress(),
		GpfdistEncrypt: fj.serverConfig.GpfdistUseSSL(),
		Prefix:         gpfilePrefix,
		// TODO: set NoReuse according to opt?
		NoReuse: !fj.serverConfig.ReuseTables(),
		JobKey:  config.GetConfigKey(),
	}
	loadengine := ext.NewExternalTableEngine(conn, engineConfig)
	err = loadengine.InitEngineExecutor(config, jobFormat)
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
	fj.flowManager.Add(gpfilePrefix, loadengine.GetEngineUniqueID(), flow)

	matches, err := filepath.Glob(config.Source.GetFilePath())
	if err != nil {
		return
	}
	numFiles := len(matches)
	if numFiles == 0 {
		return errors.Errorf("File not found: " + config.Source.GetFilePath())
	}
	gplog.Debug("Job %s created to load %v files", fj.name, numFiles)
	fj.reader = NewFileReader(fj.name, matches, jobFormat, flow, useMeta)
	return
}

// Start executes loading SQL.
func (fj *FileJob) Start(cb job.StopCallback) {
	var err error
	var startTime, endTime string
	var inserted, rejected int64

	defer func() {
		var msg string
		if err != nil {
			fj.reader.Close()
			if e := fj.loadengine.Rollback(); e != nil {
				gplog.Debug("LoadEngine Rollback failed. %v+", e)
			}
			// GetErrorLogSQL can handle empty endTime, ignore error here
			endTime, _ = fj.dbconn.GetDBTime()

			// Following SQL is only valid if error is data error.
			sql := exttable.GetErrorLogSQL(fj.loadengine.GetEngineUniqueID(), startTime, endTime)
			msg = err.Error() + fmt.Sprintf("\nUse following query to access the detailed error:\n%s\n", sql)
			gplog.Error("Job: %v error %+v, sql to get error data: %s ", fj.name, err, sql)
		}

		// Clean all resources
		if e := fj.loadengine.Clean(); e != nil {
			gplog.Debug("Rollback Clean failed. %v+", e)
		}
		if fj.dbconn != nil {
			err = fj.dbconn.Close()
		}

		cb.Stop(fj, msg)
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

	fj.reader.Start()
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
	gplog.Info("Job %s finished, inserted %v, rejected %v\n", fj.name, inserted, rejected)
}

// Stop causes loading job to stop immediately.
func (fj *FileJob) Stop(int) {
	fj.lock.Lock()
	defer fj.lock.Unlock()

	fj.reader.Close()
	fj.Wait()
}

// Wait blocks until job is finished or error.
func (fj *FileJob) Wait() {
	fj.g.Wait()
}

// GetSchedule returns the current schedule
func (fj *FileJob) GetSchedule() *shared.ConfigSchedule {
	if nil == fj.config {
		return nil
	}
	return &fj.config.Schedule
}
