package s3load

import (
	"context"
	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"sync"
	"testing"
	"time"
)

const contentwithoutpasswd = `version: v3
targets:
- gpdb:
    host: localhost
    port: 6000
    user: zhaorui
    database: postgres
    work_schema: public
    error_limit: "25"
    filter_expression: test_filter
    tables:
    - table: s3_target
      schema: public
      mode:
        insert: {}
sources:
- s3:
    uri:
    - s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/regress/small17/data0000
    content:
      csv:
        columns: []
option:
  schedule:
    max_retries: 3
    retry_interval: 15s
`

func TestNewJob(t *testing.T) {
	name := "jobs3"
	rc, ok := parse.OmniParseToS3([]byte(contentwithoutpasswd))
	assert.True(t, ok)
	jobOptions := &JobOptions{
		Config:       rc,
		ServerConfig: nil,
		Name:         name,
		Yaml:         []byte(contentwithoutpasswd),
	}
	job, err := NewJob(jobOptions)
	assert.NoError(t, err)
	assert.Equal(t, name, job.GetInfo().Name)
}

func TestCreateExtension(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	job := &S3Job{}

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

func TestCreateS3Protocol(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	job := &S3Job{}

	var gErr = errors.New("Exec error")
	cases := []struct {
		eErr        error
		expectedErr error
	}{
		{nil, nil},
		{gErr, gErr},
	}

	for i, c := range cases {
		mockdb := mock.NewMockGPDBConnection(ctrl)
		mockdb.EXPECT().Exec(gomock.Any()).Return(nil, c.eErr).AnyTimes()

		job.dbconn = mockdb
		got := job.createS3Protocol()
		if got != c.expectedErr {
			t.Errorf("case: %v, got: %v != want: %v\n", i, got, c.expectedErr)
		}
	}
}

func TestDo(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameJob, Dir: "./"})
	gpss.InitGlobalLogger(l)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	db := mock.NewMockGPDBConnection(ctrl)
	engine := mock.NewMockLoadEngine(ctrl)
	flowManager := gpfdist.NewServer("")

	info := &gpss.JobInfo{
		Type: gpss.JobTypeS3,
		Name: "name",
		ID:   "id",
	}

	ctx := context.Background()
	fj := &S3Job{
		info:        info,
		mu:          &sync.Mutex{},
		loadengine:  engine,
		dbconn:      db,
		flowManager: flowManager,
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
		db.EXPECT().Close().Return(nil)
		engine.EXPECT().Begin().Return(nil)
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeStampFormat)
		db.EXPECT().GetDBTime().Return(start, nil)
		db.EXPECT().SetContext(ctx).Return(nil).AnyTimes()
		result := make(map[string]int64)
		result["table"] = 100
		engine.EXPECT().Execute().Return(result, c.execErr)
		if c.execErr != nil {
			engine.EXPECT().Rollback().Return(nil)
			engine.EXPECT().GetErrorLogSQL(start, "").Return("get error log sql")
		} else {
			engine.EXPECT().Commit().Return(nil)
			end := startTime.Add(time.Second).Format(gpss.DateTimeStampFormat)
			db.EXPECT().GetDBTime().Return(end, nil)
			engine.EXPECT().GetRejected(start, end).Return(int64(0), nil)
		}

		engine.EXPECT().Clean().Return(nil)

		got := fj.Do(ctx)
		if got != c.expectedErr {
			t.Errorf("case: %v, got: %v != want: %v\n", i, got, c.expectedErr)
		}
	}
}

func TestPBInfo(t *testing.T) {
	cases := []struct {
		name string
		id   string
		yaml string
	}{
		{"job0", "id0", contentwithoutpasswd},
	}
	for _, c := range cases {
		info := &gpss.JobInfo{
			Yaml: []byte(c.yaml),
			Name: c.name,
			ID:   c.id,
		}
		j := &S3Job{
			info: info,
		}
		got, err := j.PBInfo()
		assert.NoError(t, err)
		assert.Equal(t, c.name, got.Name)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.yaml, got.YamlContent)
	}
}
