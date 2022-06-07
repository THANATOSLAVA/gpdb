package rabbitmqload

import (
	"context"
	"errors"
	"testing"

	gomock "github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/stretchr/testify/assert"
)

const content = `
version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    password: password
    database: gpadmin
    work_schema: public
    tables:
    - table: t1_gpss
      mode:
        insert: {}
sources:
- rabbitmq:
    host: localhost
    port: "5672"
    user: gpadmin
    password: changeme
    vhost: vhost_gpss
    queue: queue_gpss
    content:
      csv:
        columns: []
`

var ctx = context.Background()

func TestNewJob(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockFactory := NewMockFactory(ctrl)
	mockFactory.EXPECT().CreateFlow().Return(nil, nil)
	mockFactory.EXPECT().CreateFormatContainer().Return(nil, nil)
	config, ok := parse.OmniParseToRabbitMQ([]byte(content))
	assert.True(t, ok)
	opts := &Options{
		JobConfig: config,
		Factory:   mockFactory,
	}
	job, err := NewJob(opts)
	assert.NoError(t, err)
	assert.NotNil(t, job)
}

func TestPrepare(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockFlowManager := mock.NewMockFlowManager(ctrl)
	mockFlowManager.EXPECT().Add(gomock.Any(), gomock.Any(), gomock.Any())

	errExt := errors.New("create external table")
	mockExtChan := mock.NewMockExternalTableChannelService(ctrl)
	mockExtChan.EXPECT().CreateExternalTable(gomock.Any(), gomock.Any()).Return(errExt)

	mockFactory := NewMockFactory(ctrl)
	mockFactory.EXPECT().CreateFlow().Return(nil, nil)
	mockFactory.EXPECT().CreateFormatContainer().Return(nil, nil)
	mockFactory.EXPECT().CreateExtChannel(gomock.Any()).Return(mockExtChan, nil)

	config, ok := parse.OmniParseToRabbitMQ([]byte(content))
	assert.True(t, ok)
	opts := &Options{
		ServerConfig: &common.Config{},
		JobConfig:    config,
		Factory:      mockFactory,
		FlowManager:  mockFlowManager,
	}
	job, err := NewJob(opts)
	assert.NoError(t, err)
	assert.NotNil(t, job)
	got := job.Prepare(ctx, nil)
	assert.Equal(t, errExt, got)
}

const contentWithoutPassword = `version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    database: gpadmin
    work_schema: public
    tables:
    - table: t1_gpss
      mode:
        insert: {}
sources:
- rabbitmq:
    host: localhost
    port: "5672"
    user: gpadmin
    password: changeme
    vhost: vhost_gpss
    queue: queue_gpss
    content:
      csv:
        columns: []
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
		j := &Job{
			info: info,
		}
		got, err := j.PBInfo()
		assert.NoError(t, err)
		assert.Equal(t, c.name, got.Name)
		assert.Equal(t, c.id, got.Id)
		assert.Equal(t, c.yaml, got.YamlContent)
	}
}

func TestAddAndGetRows(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockFactory := NewMockFactory(ctrl)
	mockFactory.EXPECT().CreateFlow().Return(nil, nil)
	mockFactory.EXPECT().CreateFormatContainer().Return(nil, nil)
	config, ok := parse.OmniParseToRabbitMQ([]byte(content))
	assert.True(t, ok)
	opts := &Options{
		JobConfig: config,
		Factory:   mockFactory,
	}
	job, _ := NewJob(opts)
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
