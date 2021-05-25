package rabbitmqload

import (
	"context"
	"errors"
	"testing"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/common"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/stretchr/testify/assert"
)

const content = `
source:
  rabbitmq:
    host: localhost
    port: 5672
    user: gpadmin
    password: changeme
    vhost: vhost_gpss
    queue: queue_gpss
    content:
      csv:
        columns: []
channel:
  gpdb_channel:
    mode:
      insert: {}
target:
  host: 10.117.190.59
  port: 6000
  user: gpadmin
  password:
  database: gpadmin
  schema: public
  table: t1_gpss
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
