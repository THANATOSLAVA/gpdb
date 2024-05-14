package controller

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/server/loader/jobs"

	"github.com/pivotal/gp-stream-server/services"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/event"
	"github.com/pivotal/gp-stream-server/manager"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	lc "github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
)

const (
	simpleYml = `
DATABASE: testdb
USER: gpadmin
HOST: localhost
PORT: 15432
KAFKA:
   INPUT:
      SOURCE:
        BROKERS: localhost:9092
        TOPIC: test1
      FORMAT: csv
   OUTPUT:
      TABLE: tbl_1_column_text
`

	invalidYml = `
DATABASE: testdb
USER: gpadmin
HOST: localhost
PORT: 15432
VERSION: 2
FILE:
   INPUT:
      SOURCE:
        URL: images/*
      VALUE:
        COLUMNS:
        - NAME: c1
          TYPE: bytea
        FORMAT: csv
   OUTPUT:
      TABLE: tbl_1_column_text
`
)

var _ = Describe("Test list jobs", func() {
	var (
		jobServer *JobServer
		j1        gpss.Job
		j2        gpss.Job
	)
	BeforeEach(func() {
		var err error
		jm, _ := manager.NewManager()
		jobServer, _ = NewJobServer(&JobServerOptions{JobManager: jm})
		config1 := &kafkaconfig.ForeignSourceJobConfig{}
		format := &shared.DelimitedSourceDataFormat{
			Delimiter: "abc",
		}
		Expect(err).To(BeNil())
		config1.Input.Value = format
		config1.Source.Topic = "topic1"
		config1.Output = &shared.ConfigGreenplumOutput{
			Table: "fake_table",
		}
		jobOption1 := &kafkaload.JobOptions{
			Config: config1,
			Name:   "j1",
		}
		j1, err = kafkaload.NewJob(jobOption1)
		fmt.Println(err)
		Expect(err).To(BeNil())
		_, err = jobServer.jm.Upsert(context.Background(), j1)
		Expect(err).To(BeNil())

		config2 := &kafkaconfig.ForeignSourceJobConfig{}
		config2.Input.Value = format
		config2.Source.Topic = "topic2"
		config2.Output = &shared.ConfigGreenplumOutput{
			Table: "fake_table2",
		}
		jobOption2 := &kafkaload.JobOptions{
			Config: config2,
			Name:   "j2",
		}
		j2, err = kafkaload.NewJob(jobOption2)
		Expect(err).To(BeNil())
		_, err = jobServer.jm.Upsert(context.Background(), j2)
		Expect(err).To(BeNil())
	})

	It("List all jobs", func() {
		req := &api.ListJobRequest{}
		res, err := jobServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(2))
	})

	It("List jobs by JobIdentifier, job exists", func() {
		//by job name
		jobIdentifier := &api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: j1.GetInfo().Name}}
		req := &api.ListJobRequest{JobIdentifiers: []*api.JobIdentifier{jobIdentifier}}
		res, err := jobServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(1))

		// by job id
		jobIdentifier1 := &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: j1.GetInfo().ID}}
		jobIdentifier2 := &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{JobId: j2.GetInfo().ID}}
		req = &api.ListJobRequest{JobIdentifiers: []*api.JobIdentifier{jobIdentifier1, jobIdentifier2}}
		res, err = jobServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(2))
	})

	It("List jobs by JobIdentifier, job does not exist", func() {
		jobIdentifier := &api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: "unknown"}}
		req := &api.ListJobRequest{JobIdentifiers: []*api.JobIdentifier{jobIdentifier}}
		res, err := jobServer.ListJobs(context.Background(), req)
		Expect(err).NotTo(BeNil())
		Expect(res).To(BeNil())
	})
})

var _ = Describe("Test submit & remove jobs", func() {
	var (
		jobServer    *JobServer
		ctrl         *gomock.Controller
		mockJobStore *mock.MockJobStoreService
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockJobStore = mock.NewMockJobStoreService(ctrl)
		jm, _ := manager.NewManager()
		jobServer, _ = NewJobServer(&JobServerOptions{JobStore: mockJobStore, JobManager: jm})
		_, err := parse.OmniParseToJobConfig([]byte(simpleYml))
		Expect(err).To(Succeed())
	})

	AfterEach(func() {
		ctrl.Finish()
	})

	It("SubmitJobRequest", func() {
		req := &api.SubmitJobRequest{}

		// Empty YML content
		_, err := jobServer.SubmitJob(context.Background(), req)
		Expect(err).ToNot(BeNil())
		Expect(err.Error()).To(ContainSubstring(errRawYamlContentIsEmpty.Error()))

		// Wrong YML content
		req.YamlContent = "GoodBye and thanks for all the fish"
		_, err = jobServer.SubmitJob(context.Background(), req)
		Expect(err).ToNot(Succeed())

		req.YamlContent = simpleYml
		req.JobName = "hello"

		_, err = jobServer.SubmitJob(context.Background(), req)
		Expect(err).To(Succeed())

		req.YamlContent = invalidYml
		req.JobName = "invalid"
		_, err = jobServer.SubmitJob(context.Background(), req)
		Expect(err).NotTo(Succeed())
	})

	It("RemoveJobRequest", func() {
		var name = "xmen"
		req := &api.SubmitJobRequest{
			YamlContent: simpleYml,
			JobName:     name,
		}
		_, err := jobServer.SubmitJob(context.Background(), req)
		Expect(err).To(Succeed())

		id := api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: name}}
		_, err = jobServer.RemoveJob(context.Background(), &api.RemoveJobRequest{JobIdentifier: &id})
		Expect(err).To(Succeed())
	})

	It("SubmitJobRequest & RemoveJob won't be blocked by JobStore error", func() {
		var name = "xmen"
		req := &api.SubmitJobRequest{
			YamlContent: simpleYml,
			JobName:     name,
		}
		_, err := jobServer.SubmitJob(context.Background(), req)
		Expect(err).To(Succeed())
		id := api.JobIdentifier{Unit: &api.JobIdentifier_JobName{JobName: name}}
		_, err = jobServer.RemoveJob(context.Background(), &api.RemoveJobRequest{JobIdentifier: &id})
		Expect(err).To(Succeed())
	})

})

var _ = Describe("Test dryrun jobs", func() {
	var (
		jobServer     *JobServer
		ctrl          *gomock.Controller
		mockJobStore  *mock.MockJobStoreService
		mockDryServer *mock.MockJobService_DryrunServer
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockJobStore = mock.NewMockJobStoreService(ctrl)
		mockDryServer = mock.NewMockJobService_DryrunServer(ctrl)
		jm, _ := manager.NewManager()
		config := common.NewDefaultConfig()
		jobServer, _ = NewJobServer(&JobServerOptions{JobStore: mockJobStore, JobManager: jm, ServerConfig: config})
		_, err := parse.OmniParseToJobConfig([]byte(simpleYml))
		Expect(err).To(Succeed())
	})

	It("test dryrun", func() {
		name := "dryrun_job"
		req := &api.DryrunRequest{
			YamlContent: simpleYml,
			JobName:     name,
		}
		mockDryServer.EXPECT().Context().Return(context.Background())
		mockDryServer.EXPECT().SendMsg(gomock.Any()).AnyTimes().Return(nil)

		err := jobServer.Dryrun(req, mockDryServer)
		Expect(err).NotTo(Succeed())
	})
	It("test dryrun, empty config", func() {
		name := "dryrun_job"
		req := &api.DryrunRequest{
			YamlContent: "",
			JobName:     name,
		}
		err := jobServer.Dryrun(req, mockDryServer)
		Expect(util.ErrMessageContains(err, errRawYamlContentIsEmpty)).To(BeTrue())
	})

	It("test dryrun, invalid config", func() {
		name := "dryrun_job"
		req := &api.DryrunRequest{
			YamlContent: invalidYml,
			JobName:     name,
		}
		err := jobServer.Dryrun(req, mockDryServer)
		Expect(err).NotTo(Succeed())
	})
})

var _ = Describe("Test new jobs", func() {
	var (
		jobServer    *JobServer
		ctrl         *gomock.Controller
		mockJobStore *mock.MockJobStoreService
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockJobStore = mock.NewMockJobStoreService(ctrl)
		jm, _ := manager.NewManager()
		config := common.NewDefaultConfig()
		jobServer, _ = NewJobServer(&JobServerOptions{JobStore: mockJobStore, JobManager: jm, ServerConfig: config})
		_, err := parse.OmniParseToJobConfig([]byte(simpleYml))
		Expect(err).To(Succeed())
	})

	It("test new jobs", func() {
		cases := []struct {
			jobName    string
			configFile string
		}{
			{"queueJob", "../../cmd/e2e/testdata/end2end_rabbitmq_queue_csv.yml"},
			{"streamJob", "../../cmd/e2e/testdata/end2end_rabbitmq_stream_csv.yml"},
		}

		for _, c := range cases {
			name := c.jobName
			file := c.configFile
			content, err := os.ReadFile(file)
			Expect(err).To(BeNil())
			_, err = parse.OmniParseToJobConfig(content)
			Expect(err).To(BeNil())
			job, err := jobs.Create(name, string(content))
			Expect(err).To(BeNil())

			Expect(err).To(BeNil())
			Expect(name).To(Equal(job.GetInfo().Name))
			Expect(gpss.JobTypeForeignSourceRabbitMQ == job.GetInfo().Type).To(BeTrue())

			//List Job
			_, err = jobServer.jm.Upsert(context.Background(), job)
			Expect(err).To(BeNil())

			req := &api.ListJobRequest{}
			res, err := jobServer.ListJobs(context.Background(), req)
			Expect(err).To(BeNil())
			Expect(res.JobInfos).To(HaveLen(1))
			_, err = jobServer.jm.Delete(context.Background(), name)
			Expect(err).To(BeNil())
		}
	})
})

// we only mock simple response from Manager here
// since the logic of job operations are covered by manager package.
// same belows.
func TestSubmitJob(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	jm, _ := manager.NewManager()
	js, err := NewJobServer(&JobServerOptions{JobManager: jm})
	assert.NoError(t, err)
	ctx := context.Background()
	cases := []struct {
		id       string
		ok       bool
		conflict string
	}{
		{"", false, ""},
		{"id0", true, ""},
		{"id1", true, ""},
		{"id1", true, "id1"},
	}
	for _, c := range cases {
		mockJob := mock.NewMockJob(ctrl)
		mockJob.EXPECT().GetInfo().Return(gpss.JobInfo{ID: c.id, Name: c.id, Type: gpss.JobTypeForeignSourceFile}).AnyTimes()
		mockJob.EXPECT().GetJobExecSummary().Return(gpss.JobExecSummary{TotalAffectedRows: 0, TotalRejectedRows: 0}).AnyTimes()
		got, err := js.submitJob(ctx, mockJob)
		if !c.ok {
			assert.NotNil(t, err)
			assert.Nil(t, got)
			continue
		}
		assert.Nil(t, err)
		assert.Equal(t, c.id, got.GetJobId())
		if "" != c.conflict {
			assert.Contains(t, got.GetMessage(), c.conflict)
		} else {
			assert.Empty(t, got.GetMessage())
		}
	}
}

func TestGetJobStatus(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	jm, _ := manager.NewManager()
	js, err := NewJobServer(&JobServerOptions{JobManager: jm})
	assert.NoError(t, err)
	ctx := context.Background()
	req := &api.GetJobStatusRequest{
		JobIdentifier: &api.JobIdentifier{Unit: &api.JobIdentifier_JobId{
			JobId: "id0",
		}},
	}
	_, err = js.GetJobStatus(ctx, req)
	assert.Error(t, errListJobResponseEmpty, err)
}

func TestStartJob(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	ctx := context.Background()
	cases := []struct {
		id          string
		expectedErr error
	}{
		{"id0", nil},
		{"id2", nil},
		{"id3", errors.New("failed")},
	}
	for i, c := range cases {
		info := gpss.JobInfo{ID: c.id, Name: c.id}
		mockManager.EXPECT().Start(context.Background(), c.id, nil).Return(info, c.expectedErr)
		req := newStartJobRequest(c.id, nil)
		got, err := js.StartJob(ctx, req)
		assert.NoError(t, err, i)
		if nil == c.expectedErr {
			gotID := got.GetSuccessJobs()[0].JobId
			assert.Equal(t, c.id, gotID, i)
		} else {
			reason := got.GetFailedJobs()[0].FailedReason
			assert.True(t, strings.Contains(reason, c.expectedErr.Error()), i)
		}
	}
}

func TestStopJob(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	ctx := context.Background()
	cases := []struct {
		id          string
		expectedErr error
	}{
		{"id0", nil},
		{"id2", nil},
		{"id3", errors.New("failed")},
	}
	for i, c := range cases {
		info := gpss.JobInfo{ID: c.id, Name: c.id}
		mockManager.EXPECT().Stop(context.Background(), c.id).Return(info, c.expectedErr)
		req := newStopJobRequest(c.id)
		got, err := js.StopJob(ctx, req)
		assert.NoError(t, err, i)
		if nil == c.expectedErr {
			gotID := got.GetSuccessJobs()[0].JobId
			assert.Equal(t, c.id, gotID)
		} else {
			reason := got.GetFailedJobs()[0].FailedReason
			assert.True(t, strings.Contains(reason, c.expectedErr.Error()), i)
		}
	}
}

func TestRemoveJob(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	ctx := context.Background()
	cases := []struct {
		id          string
		expectedErr error
	}{
		{"id0", nil},
		{"id2", nil},
		{"id3", errors.New("failed")},
	}
	for _, c := range cases {
		info := gpss.JobInfo{ID: c.id, Name: c.id}
		mockManager.EXPECT().Delete(context.Background(), c.id).Return(info, c.expectedErr)
		req := newRemoveJobRequest(c.id)
		got, err := js.RemoveJob(ctx, req)
		assert.True(t, util.ErrMessageContains(err, c.expectedErr))
		if nil == err {
			gotID := got.GetSuccessJobs()[0].JobId
			assert.Equal(t, c.id, gotID)
		}
	}
}

func TestBatchOperation(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	ctx := context.Background()
	cases := []struct {
		successNum int
		failNum    int
	}{
		{0, 0},
		{0, 1},
		{1, 0},
		{2, 2},
		{10, 20},
		{100, 88},
	}
	for i, c := range cases {
		resp := gpss.BatchOperationResponse{
			SuccessList: make([]gpss.OperationResponse, c.successNum),
			FailList:    make([]gpss.OperationResponse, c.failNum),
		}

		// start all
		mockManager.EXPECT().StartAll(context.Background()).Return(resp)
		req := newStartAllJobRequest(nil)
		got, err := js.StartAllJobs(ctx, req)
		assert.NoError(t, err)
		assert.Len(t, got.SuccessJobs, c.successNum, i)
		assert.Len(t, got.FailedJobs, c.failNum, i)

		// stop all
		mockManager.EXPECT().StopAll(context.Background()).Return(resp)
		req1 := newStopAllJobRequest()
		got1, err := js.StopAllJobs(ctx, req1)
		assert.NoError(t, err)
		assert.Len(t, got1.SuccessJobs, c.successNum, i)
		assert.Len(t, got1.FailedJobs, c.failNum, i)

		// remove all
		mockManager.EXPECT().DeleteAll(context.Background()).Return(resp)
		req2 := newRemoveAllJobRequest()
		got2, err := js.RemoveAllJobs(ctx, req2)
		assert.NoError(t, err)
		assert.Len(t, got2.SuccessJobs, c.successNum, i)
		assert.Len(t, got2.FailedJobs, c.failNum, i)
	}
}

func TestNewS3AndListJob(t *testing.T) {
	//New job
	name := "jobs3"
	file := "../../parse/testdata/v3_simple_correct_s3.yaml"
	content, err := os.ReadFile(file)
	assert.NoError(t, err)
	_, ok := parse.OmniParseToS3(content)
	assert.True(t, ok)
	job, err := jobs.Create(name, string(content))
	assert.NoError(t, err)
	assert.Equal(t, name, job.GetInfo().Name)
	//List Job
	jm, _ := manager.NewManager()
	jobServer, _ := NewJobServer(&JobServerOptions{JobManager: jm})
	_, err = jobServer.jm.Upsert(context.Background(), job)
	Expect(err).To(BeNil())

	req := &api.ListJobRequest{}
	res, err := jobServer.ListJobs(context.Background(), req)
	Expect(err).To(BeNil())
	Expect(res.JobInfos).To(HaveLen(1))
}

func TestNewRabbitMQJob(t *testing.T) {
	//New job
	cases := []struct {
		jobName    string
		configFile string
	}{
		{"queueJob", "../../cmd/e2e/testdata/end2end_rabbitmq_queue_csv.yml"},
		{"streamJob", "../../cmd/e2e/testdata/end2end_rabbitmq_stream_csv.yml"},
	}

	for _, c := range cases {
		name := c.jobName
		file := c.configFile
		content, err := os.ReadFile(file)
		assert.NoError(t, err)
		_, err = parse.OmniParseToJobConfig(content)
		assert.Nil(t, err)
		job, err := jobs.Create(name, string(content))
		assert.NoError(t, err)
		assert.Equal(t, name, job.GetInfo().Name)
		assert.Equal(t, gpss.JobTypeForeignSourceRabbitMQ, job.GetInfo().Type)

		//List Job
		jm, _ := manager.NewManager()
		jobServer, _ := NewJobServer(&JobServerOptions{JobManager: jm})
		_, err = jobServer.jm.Upsert(context.Background(), job)
		Expect(err).To(BeNil())

		req := &api.ListJobRequest{}
		res, err := jobServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(1))
	}
}

type mockSender struct {
	grpc.ServerStream
}

func (m *mockSender) Send(resp *api.MonitorJobResponse) error {
	return nil
}

func (m *mockSender) Context() context.Context {
	return context.Background()
}

func TestMonitorJob(t *testing.T) {
	// mock
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	mockSender := &mockSender{}

	// send error
	err1 := errors.New("fake")
	req := &api.MonitorJobRequest{}
	mockManager.EXPECT().Watch(gomock.Any()).Return(nil, nil, err1)
	got := js.MonitorJob(req, mockSender)
	assert.Equal(t, got, err1)

	// send success
	events := []event.StatusEvent{
		{To: gpss.JobStatusError},
		{To: gpss.JobStatusRemoved},
		{To: gpss.JobStatusRunning},
		{To: gpss.JobStatusStopped},
	}

	ch := make(chan manager.WatchResponse)
	resps := make([]gpss.ListResponse, 0)
	mockManager.EXPECT().Watch(gomock.Any()).Return(resps, ch, nil)
	go func() {
		for _, e := range events {
			ch <- manager.WatchResponse{Event: e}
		}
		close(ch)
	}()
	got = js.MonitorJob(req, mockSender)
	assert.NoError(t, got)
}

func TestProgressJob(t *testing.T) {
	// mock
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockManager := mock.NewMockManageInterface(ctrl)
	js, err := NewJobServer(&JobServerOptions{JobManager: mockManager})
	assert.NoError(t, err)
	mockSender := &mockSender{}
	req := &api.GetCurrentProgressRequest{}

	cases := []struct {
		jobName    string
		configFile string
	}{
		{"kJob", "../../cmd/e2e/testdata/simple_correct_2.yml"},
		{"rJob", "../../cmd/e2e/testdata/end2end_rabbitmq_stream_csv.yml"},
	}
	for _, c := range cases {
		name := c.jobName
		file := c.configFile
		content, err := os.ReadFile(file)
		assert.NoError(t, err)
		_, err = parse.OmniParseToJobConfig(content)
		assert.Nil(t, err)
		job, err := jobs.Create(name, string(content))
		assert.NoError(t, err)

		switch sjob := job.(type) {
		case *kafkaload.KafkaJob:
			sjob.SetProgress(lc.NewStreamProgress(nil, nil))
		case *lc.ForeignSourceGreenplumTargetJob:
			sjob.SetProgress(lc.NewStreamProgress(nil, nil))
		}
		resp := gpss.ListResponse{Job: job}
		mockManager.EXPECT().List(gomock.Any(), gomock.Any()).Return(resp, nil)
		_, got := js.GetProgressStream(mockSender.Context(), req)
		assert.NoError(t, got)
	}
}

func TestCheckAndReset(t *testing.T) {
	cases := []struct {
		configFile  string
		expectedErr error
	}{
		{"../../parse/testdata/kafka_with_openldap_auth_shadow_password.yaml", nil},
		{"../../parse/testdata/kafka_with_openldap_auth_shadow_password_invalid.yaml", errUnshadowPassword},
		{"../../parse/testdata/kafka_with_openldap_auth_password.yaml", nil},
	}
	jm, _ := manager.NewManager()
	sconfig := common.NewDefaultConfig()
	intelligencer, err := services.NewIntelligencer()
	assert.NoError(t, err)

	for _, c := range cases {
		//New Kafka job
		content, err := os.ReadFile(c.configFile)
		assert.NoError(t, err)
		jc, _ := parse.OmniParseToJobConfig(content)
		assert.Equal(t, true, jc.IsForeignSourceKafka())

		jobServer, err := NewJobServer(&JobServerOptions{
			JobManager:   jm,
			ServerConfig: sconfig,
			Ins:          intelligencer,
		})
		assert.NoError(t, err)
		err = jobServer.checkAndReset(jc)
		assert.True(t, util.ErrMessageContains(err, c.expectedErr))
		if err == nil {
			prop := jc.ForeignSourceKafka.Properties
			if pwd, ok := prop["sasl.password"]; ok {
				// unshadow password
				assert.Equal(t, "123456", pwd)
			}
		}
	}
}

func TestAutofill(t *testing.T) {
	cases := []struct {
		configFile   string
		expectedFile string
	}{
		{"../../parse/testdata/kafka_autofill_none_avro_v2.yaml", "../../parse/testdata/kafka_autofill_none_avro_v2.golden"},
		{"../../parse/testdata/kafka_autofill_none_avro_v3.yaml", "../../parse/testdata/kafka_autofill_none_avro_v3.golden"},
	}
	jm, _ := manager.NewManager()
	sconfig := common.NewDefaultConfig()
	intelligencer, err := services.NewIntelligencer()
	assert.NoError(t, err)

	for _, c := range cases {
		//New Kafka job
		content, err := os.ReadFile(c.configFile)
		assert.NoError(t, err)

		jobServer, err := NewJobServer(&JobServerOptions{
			JobManager:   jm,
			ServerConfig: sconfig,
			Ins:          intelligencer,
		})
		assert.NoError(t, err)
		res, err := jobServer.AutofillJob(context.Background(), &api.AutofillJobRequest{
			YamlContent: string(content),
		})
		assert.NoError(t, err)

		expect, err := os.ReadFile(c.expectedFile)
		assert.NoError(t, err)
		assert.Equal(t, res.YamlContent, string(expect))
	}
}
