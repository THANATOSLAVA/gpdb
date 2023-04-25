package db_test

import (
	"context"
	"testing"

	gomock "github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/stretchr/testify/assert"
)

const (
	SQL_STATEMENT = "UDF_OR_SQL_TO_RUN"
	INTERVAL      = 5
)

func TestNewPrepareTeardownTask(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	conn := mock.NewMockGPDBConnection(ctrl)
	pre_sql := SQL_STATEMENT
	teardown_sql := SQL_STATEMENT
	task := db.NewPrepareTeardownTask(pre_sql, teardown_sql, conn)
	assert.NotNil(t, task)
	assert.Equal(t, task.PrepareSQL, SQL_STATEMENT)
	assert.Equal(t, task.TeardownSQL, SQL_STATEMENT)
}

func TestExecuteTask(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpkafkaE2e, Dir: "./"})
	gpss.InitGlobalLogger(l)

	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	conn := mock.NewMockGPDBConnection(ctrl)
	pre_sql := SQL_STATEMENT
	teardown_sql := SQL_STATEMENT
	task := db.NewPrepareTeardownTask(pre_sql, teardown_sql, conn)
	assert.NotNil(t, task)

	conn.EXPECT().Begin().Return(nil).AnyTimes()
	conn.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
	conn.EXPECT().Commit().Return(nil).AnyTimes()
	err := task.ExecuteTask(context.Background(), db.PREPARE_TASK)
	assert.Nil(t, err)
	err = task.ExecuteTask(context.Background(), db.TEARDOWN_TASK)
	assert.Nil(t, err)
}
