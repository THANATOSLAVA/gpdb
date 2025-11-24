package common_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"os"
	"time"

	"github.com/blang/semver"
	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	common2 "github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/version"
)

var _ = Describe("job test", func() {
	It("job prepare success", func() {
		mockCtrl := gomock.NewController(T)
		defer mockCtrl.Finish()
		delegatedJob := mock.NewMockForeignSourceJob(mockCtrl)
		databaseConnection := mock.NewMockGPDBConnection(mockCtrl)
		sourceReader := mock.NewMockSourceReader(mockCtrl)

		databaseConnection.EXPECT().GetGPDBVersion().Return(&semver.Version{
			Major: 6,
		}, nil)
		databaseConnection.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).AnyTimes().Return(nil, nil)
		databaseConnection.EXPECT().CreateExtensions().Return(nil)
		databaseConnection.EXPECT().GetExtTableInfo("public", gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().ExecSQLQuery(gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().ExplainSQLQuery(gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().GetGpfmtVersion().Return(version.GetBuildTag()+"-1", nil)
		databaseConnection.EXPECT().GetDataflowVersion().Return(version.GetBuildTag()+"-1", nil)
		connectionFactory := common.NewStaticConnectionFactory(databaseConnection)

		sourceReader.EXPECT().LinkDownstream(gomock.Any()).Return()

		file := "../../../cmd/e2e/testdata/end2end_rabbitmq_queue_csv.yml"
		content, err := os.ReadFile(file)
		Expect(err).To(BeNil())
		config, err := parse.OmniParseToJobConfig(content)
		Expect(err).To(BeNil())
		Expect(config).NotTo(BeNil())

		delegatedJob.EXPECT().SetJobLogger(gomock.Any())
		delegatedJob.EXPECT().GetDatabaseConnectionConfig().Return(config.ForeignSourceRabbitMQ.DBConnection)
		delegatedJob.EXPECT().GetPrepareTeardownTaskOptions().Return(config.ForeignSourceRabbitMQ.Task)
		delegatedJob.EXPECT().GetReadBuffer().Return(200)
		delegatedJob.EXPECT().InitFormatContainer().Return(format.NewSingleFormatContainer(config.ForeignSourceRabbitMQ.Input.Data, 0))
		delegatedJob.EXPECT().GetExternalTablePrefix().Times(2).Return("gprabbitmq")
		delegatedJob.EXPECT().GetConfigKey().Return(config.ForeignSourceRabbitMQ.GetConfigKey())
		delegatedJob.EXPECT().GetConfigCommonContainer().AnyTimes().Return(config.ForeignSourceRabbitMQ)
		offsetHistoryStore := &common.DummyOffsetHistoryStore{}
		delegatedJob.EXPECT().InitOffsetHistoryStore(gomock.Any()).Return(offsetHistoryStore, nil)
		delegatedJob.EXPECT().GetBatchCommitOptions().Return(config.ForeignSourceRabbitMQ.Commit)
		delegatedJob.EXPECT().InitSourceReader(gomock.Any(), offsetHistoryStore).Return(sourceReader, nil)

		serverConfig := common2.NewDefaultConfig()
		server := gpfdist.NewServer("127.0.0.1")

		info := &gpss.JobInfo{
			Name: "test",
			Yaml: config.GetYamlContent(),
		}
		job := common.NewGPTargetJob(info, serverConfig, server, delegatedJob)
		job.SetConnectionFactory(connectionFactory)
		Expect(job).NotTo(BeNil())
		Expect(job.GetInfo()).NotTo(BeNil())

		summary := job.GetJobExecSummary()
		Expect(summary.TotalAffectedRows == gpss.UnknownRows).To(BeTrue())
		Expect(summary.TotalRejectedRows == gpss.UnknownRows).To(BeTrue())

		pbInfo, err := job.PBInfo()
		Expect(pbInfo).NotTo(BeNil())
		Expect(err).To(BeNil())

		err = job.Prepare(context.Background(), nil)
		Expect(err).To(BeNil())
	})

	It("job prepare failed", func() {
		mockCtrl := gomock.NewController(T)
		defer mockCtrl.Finish()
		delegatedJob := mock.NewMockForeignSourceJob(mockCtrl)
		databaseConnection := mock.NewMockGPDBConnection(mockCtrl)

		databaseConnection.EXPECT().GetGPDBVersion().Return(&semver.Version{
			Major: 6,
		}, nil)
		databaseConnection.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).AnyTimes().Return(nil, nil)
		databaseConnection.EXPECT().CreateExtensions().Return(nil)
		databaseConnection.EXPECT().GetExtTableInfo("public", gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().ExecSQLQuery(gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().ExplainSQLQuery(gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().GetGpfmtVersion().Return(version.GetBuildTag()+"-1", nil)
		databaseConnection.EXPECT().GetDataflowVersion().Return(version.GetBuildTag()+"-1", nil)
		databaseConnection.EXPECT().Close().Return(nil)
		connectionFactory := common.NewStaticConnectionFactory(databaseConnection)

		file := "../../../cmd/e2e/testdata/end2end_rabbitmq_queue_csv.yml"
		content, err := os.ReadFile(file)
		Expect(err).To(BeNil())
		config, err := parse.OmniParseToJobConfig(content)
		Expect(err).To(BeNil())
		Expect(config).NotTo(BeNil())

		delegatedJob.EXPECT().SetJobLogger(gomock.Any())
		delegatedJob.EXPECT().GetDatabaseConnectionConfig().Return(config.ForeignSourceRabbitMQ.DBConnection)
		delegatedJob.EXPECT().GetPrepareTeardownTaskOptions().Return(config.ForeignSourceRabbitMQ.Task)
		delegatedJob.EXPECT().InitFormatContainer().Return(format.NewSingleFormatContainer(config.ForeignSourceRabbitMQ.Input.Data, 0))
		delegatedJob.EXPECT().GetReadBuffer().Return(200)
		delegatedJob.EXPECT().GetExternalTablePrefix().Times(2).Return("gprabbitmq")
		delegatedJob.EXPECT().GetConfigKey().Return(config.ForeignSourceRabbitMQ.GetConfigKey())
		delegatedJob.EXPECT().GetConfigCommonContainer().AnyTimes().Return(config.ForeignSourceRabbitMQ)
		offsetHistoryStore := &common.DummyOffsetHistoryStore{}
		delegatedJob.EXPECT().InitOffsetHistoryStore(gomock.Any()).Return(offsetHistoryStore, nil)
		delegatedJob.EXPECT().GetBatchCommitOptions().Return(config.ForeignSourceRabbitMQ.Commit)

		expectedErr := errors.New("init source reader error")
		delegatedJob.EXPECT().InitSourceReader(gomock.Any(), offsetHistoryStore).Return(nil, expectedErr)

		serverConfig := common2.NewDefaultConfig()
		server := gpfdist.NewServer("127.0.0.1")
		info := &gpss.JobInfo{
			Name: "test",
			Yaml: config.GetYamlContent(),
		}
		job := common.NewGPTargetJob(info, serverConfig, server, delegatedJob)
		job.SetConnectionFactory(connectionFactory)
		Expect(job).NotTo(BeNil())
		Expect(job.GetInfo()).NotTo(BeNil())

		summary := job.GetJobExecSummary()
		Expect(summary.TotalAffectedRows == gpss.UnknownRows).To(BeTrue())
		Expect(summary.TotalRejectedRows == gpss.UnknownRows).To(BeTrue())

		pbInfo, err := job.PBInfo()
		Expect(pbInfo).NotTo(BeNil())
		Expect(err).To(BeNil())

		err = job.Prepare(context.Background(), nil)
		Expect(errors.Is(err, expectedErr)).To(BeTrue())
	})

	It("job do success", func() {
		n := time.Now().In(time.UTC)
		now := n.Format(gpss.DBTimeFormat)

		mockCtrl := gomock.NewController(T)
		defer mockCtrl.Finish()
		delegatedJob := mock.NewMockForeignSourceJob(mockCtrl)
		databaseConnection := mock.NewMockGPDBConnection(mockCtrl)
		sourceReader := mock.NewMockSourceReader(mockCtrl)
		sourceReader.EXPECT().Err().Return(nil)

		databaseConnection.EXPECT().GetGPDBVersion().Return(&semver.Version{
			Major: 6,
		}, nil)
		databaseConnection.EXPECT().DescribeTable(gomock.Any(), gomock.Any()).AnyTimes().Return(nil, nil)
		databaseConnection.EXPECT().CreateExtensions().Return(nil)
		databaseConnection.EXPECT().GetExtTableInfo("public", gomock.Any()).Return(nil, nil)
		databaseConnection.EXPECT().ExecSQLQuery(gomock.Any()).AnyTimes().Return(driver.RowsAffected(1), nil)
		databaseConnection.EXPECT().ExplainSQLQuery(gomock.Any()).AnyTimes().Return(driver.RowsAffected(1), nil)
		databaseConnection.EXPECT().GetGpfmtVersion().Return(version.GetBuildTag()+"-1", nil)
		databaseConnection.EXPECT().GetDataflowVersion().Return(version.GetBuildTag()+"-1", nil)
		databaseConnection.EXPECT().GetDBTime().AnyTimes().Return(now, nil)
		databaseConnection.EXPECT().SetContext(gomock.Any()).AnyTimes().Return(nil)
		databaseConnection.EXPECT().Begin().AnyTimes().Return(nil)
		databaseConnection.EXPECT().Commit().AnyTimes().Return(nil)
		databaseConnection.EXPECT().Close().AnyTimes().Return(nil)
		databaseConnection.EXPECT().Get(gomock.Any(), gomock.Any()).AnyTimes().Return(nil)
		connectionFactory := common.NewStaticConnectionFactory(databaseConnection)

		var downstream flow.PutFlow
		sourceReader.EXPECT().LinkDownstream(gomock.Any()).Do(func(f flow.PutFlow) {
			downstream = f
		})
		sourceReader.EXPECT().Start(gomock.Any()).DoAndReturn(func(ctx context.Context) error {
			go func() {
				downstream.Close()
				gpss.Glogger.Infof("close downstream in unit test...")
			}()
			return nil
		})
		sourceReader.EXPECT().Commit().AnyTimes().Return(nil)
		sourceReader.EXPECT().Close().Return()

		file := "../../../cmd/e2e/testdata/end2end_rabbitmq_queue_csv.yml"
		content, err := os.ReadFile(file)
		Expect(err).To(BeNil())
		config, err := parse.OmniParseToJobConfig(content)
		Expect(err).To(BeNil())
		Expect(config).NotTo(BeNil())

		delegatedJob.EXPECT().SetJobLogger(gomock.Any())
		delegatedJob.EXPECT().GetDatabaseConnectionConfig().Return(config.ForeignSourceRabbitMQ.DBConnection)
		delegatedJob.EXPECT().GetPrepareTeardownTaskOptions().Times(2).Return(config.ForeignSourceRabbitMQ.Task)
		delegatedJob.EXPECT().InitFormatContainer().Return(format.NewSingleFormatContainer(config.ForeignSourceRabbitMQ.Input.Data, 0))
		delegatedJob.EXPECT().GetReadBuffer().Return(200)
		delegatedJob.EXPECT().GetExternalTablePrefix().Times(3).Return("gprabbitmq")
		delegatedJob.EXPECT().GetConfigKey().Return(config.ForeignSourceRabbitMQ.GetConfigKey())
		delegatedJob.EXPECT().GetConfigCommonContainer().AnyTimes().Return(config.ForeignSourceRabbitMQ)
		offsetHistoryStore := &common.DummyOffsetHistoryStore{}
		delegatedJob.EXPECT().InitOffsetHistoryStore(gomock.Any()).Return(offsetHistoryStore, nil)
		delegatedJob.EXPECT().GetBatchCommitOptions().Return(config.ForeignSourceRabbitMQ.Commit)
		delegatedJob.EXPECT().InitSourceReader(gomock.Any(), offsetHistoryStore).Return(sourceReader, nil)
		delegatedJob.EXPECT().GetConsistency().AnyTimes().Return(shared.ConsistencyAtLeast)

		serverConfig := common2.NewDefaultConfig()
		server := gpfdist.NewServer("127.0.0.1")
		info := &gpss.JobInfo{
			ID:   "test",
			Name: "test",
			Yaml: config.GetYamlContent(),
		}
		job := common.NewGPTargetJob(info, serverConfig, server, delegatedJob)
		job.SetConnectionFactory(connectionFactory)
		Expect(job).NotTo(BeNil())
		Expect(job.GetInfo()).NotTo(BeNil())

		summary := job.GetJobExecSummary()
		Expect(summary.TotalAffectedRows == gpss.UnknownRows).To(BeTrue())
		Expect(summary.TotalRejectedRows == gpss.UnknownRows).To(BeTrue())

		pbInfo, err := job.PBInfo()
		Expect(pbInfo).NotTo(BeNil())
		Expect(err).To(BeNil())

		err = job.Prepare(context.Background(), nil)
		Expect(err).To(BeNil())

		err = job.Do(context.Background())
		Expect(err).To(BeNil())
	})
})
