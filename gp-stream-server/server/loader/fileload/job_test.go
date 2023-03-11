package fileload

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

func TestNewJob(t *testing.T) {
	cases := []struct {
		name        string
		yaml        []byte
		maxRetries  int
		expectedErr error
		isConfigNil bool
	}{
		{"name0", nil, 0, nil, false},
		{"name1", []byte("yaml1"), 1, nil, false},
		{"name2", []byte("yaml2"), 2, nil, false},
		{"", []byte("yaml3"), 3, nil, false},    // name is empty
		{"name3", nil, 4, errEmptyConfig, true}, // err returned
	}

	for i, c := range cases {
		options := &JobOptions{
			Name: c.name,
			Yaml: c.yaml,
		}
		if !c.isConfigNil {
			options.Config = &fileconfig.Config{
				Schedule: shared.ConfigSchedule{
					MaxRetries: c.maxRetries,
				},
			}
		}

		got, err := NewJob(options)
		assert.Equal(t, c.expectedErr, err, i)
		if nil != err {
			assert.Nil(t, got, i)
			continue
		}
		if "" != c.name {
			assert.Equal(t, c.name, got.getName(), i)
		} else {
			assert.Equal(t, got.getID(), got.getName(), i)
		}
		assert.Equal(t, c.yaml, got.GetInfo().Yaml, i)
		assert.Equal(t, c.maxRetries, got.GetInfo().MaxRetries, i)
	}
}

func TestCreateExtension(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	job := &FileJob{}

	var gErr = errors.New("create extension gpss")
	var dErr = errors.New("create extension dataflow")
	cases := []struct {
		gpssErr     error
		dataflowErr error
		expectedErr error
	}{
		{nil, nil, nil},
		{gErr, nil, gErr},
		{nil, dErr, dErr},
	}

	for i, c := range cases {
		mockdb := mock.NewMockGPDBConnection(ctrl)
		mockdb.EXPECT().CreateExtension("gpss").Return(c.gpssErr)
		mockdb.EXPECT().CreateExtension("dataflow").Return(c.dataflowErr).AnyTimes()
		job.dbconn = mockdb
		got := job.createExtension()
		if got != c.expectedErr {
			t.Errorf("case: %v, got: %v != want: %v\n", i, got, c.expectedErr)
		}
	}
}

func TestDo(t *testing.T) {
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)

	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	fr := newFileReader(t, pf, true)
	info := &gpss.JobInfo{
		Type: gpss.JobTypeFile,
		Name: "name",
		ID:   "id",
	}
	cfg := &fileconfig.Config{
		Task: fileconfig.ConfigTask{
			PrepareSQL:  "prepare sql",
			TeardownSQL: "teardown sql",
		},
	}
	ctx := context.Background()
	job := &FileJob{
		info:       info,
		config:     cfg,
		loadengine: engine,
		dbconn:     db,
		reader:     fr,
		mu:         &sync.Mutex{},
	}

	var execErr = errors.New("fail to execute engine")
	cases := []struct {
		execErr     error
		expectedErr error
	}{
		{nil, nil},
		{execErr, execErr},
	}

	for i, c := range cases {
		pf.EXPECT().Put(gomock.Any(), gomock.Any()).AnyTimes().Return(int64(100))
		pf.EXPECT().Close().AnyTimes()
		db.EXPECT().Close().AnyTimes().Return(nil)
		engine.EXPECT().Begin().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		result := make(map[string]int64)
		result["table"] = 100
		engine.EXPECT().Execute().Return(result, c.execErr)
		end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
		if c.execErr != nil {
			engine.EXPECT().Rollback().Return(nil)
			engine.EXPECT().GetErrorLogSQL(start, "").AnyTimes().Return("get error log sql")
		} else {
			engine.EXPECT().Commit().Return(nil)
			db.EXPECT().GetDBTime().Return(end, nil)
		}
		engine.EXPECT().GetRejected(start, end).AnyTimes().Return(int64(0), nil)

		engine.EXPECT().Clean().AnyTimes().Return(nil)
		db.EXPECT().Begin().Return(nil).AnyTimes()
		db.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
		db.EXPECT().Commit().Return(nil).AnyTimes()
		got := job.Do(ctx)
		if got != c.expectedErr {
			t.Errorf("case: %v, got: %v != want: %v\n", i, got, c.expectedErr)
		}
	}
}

const content = `
version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    password: password
    database: testdb
    work_schema: public
    error_limit: "25"
    tables:
    - table: tbl_1_column_text
      schema: public
      mode:
        insert: {}
sources:
- file:
    uri:
    - file:///tmp/data.csv
    content:
      avro:
        schema_url: http://localhost:8081
`

const contentWithoutPassword = `version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    database: testdb
    work_schema: public
    error_limit: "25"
    tables:
    - table: tbl_1_column_text
      schema: public
      mode:
        insert: {}
sources:
- file:
    uri:
    - file:///tmp/data.csv
    content:
      avro:
        schema_url: http://localhost:8081
`

func TestPBInfo(t *testing.T) {
	cases := []struct {
		name              string
		id                string
		yaml              string
		totalAffectedRows int64
		totalRejectedRows int64
	}{
		{"job0", "id0", contentWithoutPassword, 0, 0},
		{"job1", "id1", contentWithoutPassword, 1, -1},
	}
	for _, c := range cases {
		info := &gpss.JobInfo{
			Yaml: []byte(content),
			Name: c.name,
			ID:   c.id,
		}
		j := &FileJob{
			info:              info,
			totalAffectedRows: c.totalAffectedRows,
			totalRejectedRows: c.totalRejectedRows,
		}
		got, err := j.PBInfo()
		assert.NoError(t, err)
		assert.Equal(t, c.name, got.Name)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.yaml, got.YamlContent)
		assert.Equal(t, c.totalAffectedRows, got.TotalAffectedRows)
		assert.Equal(t, c.totalRejectedRows, got.TotalRejectedRows)
	}
}

func TestDryRunPrepare(t *testing.T) {
	_, err := os.Create("/tmp/data.csv")
	if err != nil {
		t.Errorf("Test dryRunPrepare: Create file failed: %s.\n", err)
	}
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)
	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	fr := newFileReader(t, pf, true)
	info := &gpss.JobInfo{
		Type: gpss.JobTypeFile,
		Name: "name",
		ID:   "id",
	}
	cfg, _ := parse.OmniParseToFile([]byte(contentWithoutPassword))
	ctx := context.Background()
	serverConfig, _ := common.GetConfig("")
	job := &FileJob{
		info:         info,
		config:       cfg,
		loadengine:   engine,
		dbconn:       db,
		reader:       fr,
		mu:           &sync.Mutex{},
		serverConfig: serverConfig,
	}

	db.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
	db.EXPECT().ExecSQLQuery(gomock.Any()).Return(nil, nil).AnyTimes()
	db.EXPECT().Close().Return(nil).AnyTimes()
	db.EXPECT().CreateExtension(gomock.Any()).Return(nil).AnyTimes()
	db.EXPECT().CreateTable(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	db.EXPECT().GetExtTableInfo(gomock.Any(), gomock.Any()).Return(nil, nil)
	db.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).Return(nil, nil)
	engine.EXPECT().Clean().Return(nil).AnyTimes()
	err = job.dryRunPrepare(ctx, nil)
	if err != nil {
		t.Errorf("Test dryRunPrepare: failed %v\n", err)
	}
}

func TestDryRunDo(t *testing.T) {
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)
	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	info := &gpss.JobInfo{
		Type: gpss.JobTypeFile,
		Name: "name",
		ID:   "id",
	}
	ctx := context.Background()
	var execErr = errors.New("fail to execute engine")
	cases := []struct {
		execErr     error
		expectedErr error
	}{
		{nil, nil},
		{execErr, execErr},
	}
	for i, c := range cases {
		fr := newFileReader(t, pf, true)
		job := &FileJob{
			info:       info,
			loadengine: engine,
			dbconn:     db,
			reader:     fr,
			mu:         &sync.Mutex{},
		}
		pf.EXPECT().Put(gomock.Any(), gomock.Any()).AnyTimes().Return(int64(100))
		pf.EXPECT().Close().AnyTimes()
		db.EXPECT().Close().AnyTimes().Return(nil)
		engine.EXPECT().Begin().AnyTimes().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		result := make(map[string]int64)
		result["table"] = 100
		engine.EXPECT().Execute().Return(result, c.execErr)
		end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
		if c.execErr != nil {
			engine.EXPECT().Rollback().AnyTimes().Return(nil)
			engine.EXPECT().GetErrorLogSQL(start, "").AnyTimes().Return("get error log sql")
		} else {
			engine.EXPECT().Commit().AnyTimes().Return(nil)
			db.EXPECT().GetDBTime().Return(end, nil)
		}
		engine.EXPECT().GetRejected(start, end).AnyTimes().Return(int64(0), nil)
		engine.EXPECT().Clean().AnyTimes().Return(nil)
		err := job.dryRunDo(ctx)
		if err != c.expectedErr {
			t.Errorf("case: %v, err: %v != want: %v\n", i, err, c.expectedErr)
		}
	}
}

func TestAddAndGetRows(t *testing.T) {
	options := &JobOptions{
		Name: "testName",
		Yaml: []byte("yaml1"),
	}
	options.Config = &fileconfig.Config{
		Schedule: shared.ConfigSchedule{
			MaxRetries: 1,
		},
	}
	job, _ := NewJob(options)
	assert.Equal(t, job.totalAffectedRows, int64(gpss.UnknownRows))
	assert.Equal(t, job.totalRejectedRows, int64(gpss.UnknownRows))

	job.addTotalAffectedRows(10)
	job.addTotalRejectedRows(5)

	assert.Equal(t, job.totalAffectedRows, int64(10))
	assert.Equal(t, job.totalRejectedRows, int64(5))

	job.addTotalAffectedRows(10)
	job.addTotalRejectedRows(5)

	assert.Equal(t, job.totalAffectedRows, int64(20))
	assert.Equal(t, job.totalRejectedRows, int64(10))
}

func TestTotalAffectedAndRejectedRowsAfterDo(t *testing.T) {
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)

	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	fr := newFileReader(t, pf, true)
	info := &gpss.JobInfo{
		Type: gpss.JobTypeFile,
		Name: "name",
		ID:   "id",
	}
	cfg := &fileconfig.Config{
		Task: fileconfig.ConfigTask{
			PrepareSQL:  "prepare sql",
			TeardownSQL: "teardown sql",
		},
	}
	ctx := context.Background()
	job := &FileJob{
		info:       info,
		config:     cfg,
		loadengine: engine,
		dbconn:     db,
		reader:     fr,
		mu:         &sync.Mutex{},
	}

	cases := []struct {
		execResult            map[string]int64
		rejected              int64
		expectedTotalAffected int64
		expectedTotalRejected int64
	}{
		{map[string]int64{
			"table1": 5,
			"table2": 15,
		}, 10, 20, 10},
		{map[string]int64{
			"table3": 15,
			"table4": 15,
		}, 20, 50, 30},
	}

	for i, c := range cases {
		pf.EXPECT().Put(gomock.Any(), gomock.Any()).AnyTimes().Return(int64(100))
		pf.EXPECT().Close().AnyTimes()
		db.EXPECT().Close().Return(nil)
		engine.EXPECT().Begin().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		engine.EXPECT().Execute().Return(c.execResult, nil)
		engine.EXPECT().Commit().Return(nil)
		end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(end, nil)
		engine.EXPECT().GetRejected(start, end).Return(c.rejected, nil)

		engine.EXPECT().Clean().Return(nil)
		db.EXPECT().Begin().Return(nil).AnyTimes()
		db.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
		db.EXPECT().Commit().Return(nil).AnyTimes()
		err := job.Do(ctx)
		if err != nil {
			t.Errorf("case: %v, err: %v\n", i, err)
		}

		assert.Equal(t, job.totalAffectedRows, c.expectedTotalAffected)
		assert.Equal(t, job.totalRejectedRows, c.expectedTotalRejected)
	}
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameKafkaJob, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
