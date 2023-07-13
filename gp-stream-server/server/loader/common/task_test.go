package common_test

import (
	"context"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"time"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	mock "github.com/pivotal/gp-stream-server/mocks"
)

const (
	SQL_STATEMENT = "UDF_OR_SQL_TO_RUN"
	INTERVAL      = 5
)

var _ = Describe("task test", func() {
	var ctrl *gomock.Controller
	var conn *mock.MockGPDBConnection
	var config *kafkaconfig.ForeignSourceJobConfig
	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		conn = mock.NewMockGPDBConnection(ctrl)
		config = &kafkaconfig.ForeignSourceJobConfig{}
		config.Task.BatchSQL = SQL_STATEMENT
		config.Task.BatchInterval = INTERVAL
	})

	It("test new batch task", func() {
		task := common.NewBatchTask(config.Task.BatchSQL, int64(config.Task.BatchInterval), conn)
		Expect(task).NotTo(BeNil())
		Expect(task.BatchSQL).To(Equal(SQL_STATEMENT))
		Expect(task.BatchInterval).To(Equal(int64(INTERVAL)))
	})

	It("test batch sql execution on batch interval", func() {
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeFormat)
		conn.EXPECT().GetDBTime().Return(start, nil).AnyTimes()
		conn.EXPECT().Begin().Return(nil).AnyTimes()
		conn.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
		conn.EXPECT().Commit().Return(nil).AnyTimes()
		task := common.NewBatchTask(config.Task.BatchSQL, int64(config.Task.BatchInterval), conn)
		Expect(task).NotTo(BeNil())
		err := task.ExecuteTaskOnBatchInterval(context.Background(), 0)
		Expect(err).To(BeNil())
	})

	It("test batch sql execution", func() {
		startTime := time.Now()
		start := startTime.Format(gpss.DateTimeFormat)
		conn.EXPECT().GetDBTime().Return(start, nil).AnyTimes()
		conn.EXPECT().Begin().Return(nil).AnyTimes()
		conn.EXPECT().Exec(gomock.Any()).Return(nil, nil).AnyTimes()
		conn.EXPECT().Commit().Return(nil).AnyTimes()
		task := common.NewBatchTask(config.Task.BatchSQL, int64(config.Task.BatchInterval), conn)
		Expect(task).NotTo(BeNil())
		err := task.ExecuteTask(context.Background(), 0)
		Expect(err).To(BeNil())
	})
})
