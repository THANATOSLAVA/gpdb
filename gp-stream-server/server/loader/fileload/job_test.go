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
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)
	ctrl := gomock.NewController(t)
	pf := mock.NewMockPutFlow(ctrl)

	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	fr := newFileReader(t, pf)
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
		pf.EXPECT().Put(gomock.Any(), gomock.Any()).Return(int64(100))
		pf.EXPECT().Close()
		db.EXPECT().Close().Return(nil)
		engine.EXPECT().Begin().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		result := make(map[string]int64)
		result["table"] = 100
		engine.EXPECT().Execute().Return(result, c.execErr)
		if c.execErr != nil {
			engine.EXPECT().Rollback().Return(nil)
			engine.EXPECT().GetErrorLogSQL(start, "").Return("get error log sql")
		} else {
			engine.EXPECT().Commit().Return(nil)
		}
		end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(end, nil)
		engine.EXPECT().GetRejected(start, end).Return(int64(0), nil)

		engine.EXPECT().Clean().Return(nil)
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
		name string
		id   string
		yaml string
	}{
		{"job0", "id0", contentWithoutPassword},
	}
	for _, c := range cases {
		info := &gpss.JobInfo{
			Yaml: []byte(content),
			Name: c.name,
			ID:   c.id,
		}
		j := &FileJob{
			info: info,
		}
		got, err := j.PBInfo()
		assert.NoError(t, err)
		assert.Equal(t, c.name, got.Name)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.yaml, got.YamlContent)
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
	fr := newFileReader(t, pf)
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
	fr := newFileReader(t, pf)
	info := &gpss.JobInfo{
		Type: gpss.JobTypeFile,
		Name: "name",
		ID:   "id",
	}
	ctx := context.Background()
	job := &FileJob{
		info:       info,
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
		pf.EXPECT().Put(gomock.Any(), gomock.Any()).Return(int64(100))
		pf.EXPECT().Close()
		db.EXPECT().Close().Return(nil)
		engine.EXPECT().Begin().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		result := make(map[string]int64)
		result["table"] = 100
		engine.EXPECT().Execute().Return(result, c.execErr)
		if c.execErr != nil {
			engine.EXPECT().Rollback().Return(nil)
			engine.EXPECT().GetErrorLogSQL(start, "").Return("get error log sql")
		} else {
			engine.EXPECT().Commit().Return(nil)
		}
		end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(end, nil)
		engine.EXPECT().GetRejected(start, end).Return(int64(0), nil)
		engine.EXPECT().Clean().Return(nil)
		err := job.dryRunDo(ctx)
		if err != c.expectedErr {
			t.Errorf("case: %v, err: %v != want: %v\n", i, err, c.expectedErr)
		}
	}
}
