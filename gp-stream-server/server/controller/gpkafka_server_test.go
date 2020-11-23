package controller

import (
	"context"
	"fmt"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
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
)

var _ = Describe("Test list jobs", func() {
	var (
		gpkafkaServer *GpkafkaServer
		j1            job.Job
		j2            job.Job
		ctrl          *gomock.Controller
	)
	BeforeEach(func() {
		var err error
		ctrl = gomock.NewController(T)
		mockJobCollectService := mock.NewMockJobCollectService(ctrl)
		mockJobCollectService.EXPECT().Inc(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
		mockJobCollectService.EXPECT().Dec(gomock.Any(), gomock.Any()).Return(nil).AnyTimes()

		gpkafkaServer = NewGpkafkaServer(nil, nil, mockJobCollectService, nil)
		config1 := &kafkaconfig.Config{}
		format := &shared.DelimitedFormat{
			Delimiter: "abc",
		}
		Expect(err).To(BeNil())
		config1.Input.Value = format
		config1.Source.Topic = "topic1"
		jobOption1 := &kafkaload.JobOption{
			Config: config1,
			Name:   "j1",
		}
		j1, err = kafkaload.NewJob(jobOption1)
		fmt.Println(err)
		Expect(err).To(BeNil())
		gpkafkaServer.jobManager.PutJob(j1, nil)

		config2 := &kafkaconfig.Config{}
		config2.Input.Value = format
		config2.Source.Topic = "topic2"
		jobOption2 := &kafkaload.JobOption{
			Config: config2,
			Name:   "j2",
		}
		j2, err = kafkaload.NewJob(jobOption2)
		Expect(err).To(BeNil())
		gpkafkaServer.jobManager.PutJob(j2, nil)
	})

	AfterEach(func() {
		ctrl.Finish()
	})

	It("List all jobs", func() {
		req := &jobapi.ListJobRequest{}
		res, err := gpkafkaServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(2))
	})

	It("List jobs by JobIdentifier, job exists", func() {
		//by job name
		jobIdentifier := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobName{JobName: j1.GetName()}}
		req := &jobapi.ListJobRequest{JobIdentifiers: []*jobapi.JobIdentifier{jobIdentifier}}
		res, err := gpkafkaServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(1))

		// by job id
		jobIdentifier1 := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: j1.GetUniqueKey()}}
		jobIdentifier2 := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: j2.GetUniqueKey()}}
		req = &jobapi.ListJobRequest{JobIdentifiers: []*jobapi.JobIdentifier{jobIdentifier1, jobIdentifier2}}
		res, err = gpkafkaServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(2))
	})

	It("List jobs by JobIdentifier, job not exists", func() {
		jobIdentifier := &jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobName{JobName: j1.GetUniqueKey()}}
		req := &jobapi.ListJobRequest{JobIdentifiers: []*jobapi.JobIdentifier{jobIdentifier}}
		res, err := gpkafkaServer.ListJobs(context.Background(), req)
		Expect(err).To(BeNil())
		Expect(res.JobInfos).To(HaveLen(0))
	})
})

var _ = Describe("Test submit & remove jobs", func() {
	var (
		gpkafkaServer    *GpkafkaServer
		ctrl             *gomock.Controller
		mockJobStore     *mock.MockJobStoreService
		mockJobCollector *mock.MockJobCollectService
		simpleJobId      string
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockJobCollector = mock.NewMockJobCollectService(ctrl)
		mockJobStore = mock.NewMockJobStoreService(ctrl)

		gpkafkaServer = NewGpkafkaServer(nil, nil, mockJobCollector, mockJobStore)
		cnf, err := parse.OmniParseToJobConfig([]byte(simpleYml))
		Expect(err).To(Succeed())
		simpleJobId, err = gpkafkaServer.genJobID(cnf)
		Expect(err).To(Succeed())
	})

	AfterEach(func() {
		ctrl.Finish()
	})

	It("SubmitRawJobRequest", func() {
		req := &jobapi.SubmitRawJobRequest{}

		// Empty YML content
		_, err := gpkafkaServer.SubmitRawJob(context.Background(), req)
		Expect(err).ToNot(BeNil())
		Expect(err.Error()).To(ContainSubstring(errRawYamlContentIsEmpty.Error()))

		// Wrong YML content
		req.YamlContent = "GoodBye and thanks for all the fish"
		_, err = gpkafkaServer.SubmitRawJob(context.Background(), req)
		Expect(err).ToNot(Succeed())

		req.YamlContent = simpleYml
		req.JobName = "hello"

		addReq := &gpss.JobStoreAddRequest{
			ID:         simpleJobId,
			Name:       req.JobName,
			YmlContent: []byte(req.YamlContent),
		}
		mockJobCollector.EXPECT().Inc(gomock.Any(), gomock.Any()).Return(nil).Times(1)
		mockJobStore.EXPECT().Add(gomock.Any(), addReq).Times(1)
		_, err = gpkafkaServer.SubmitRawJob(context.Background(), req)
		Expect(err).To(Succeed())
	})

	It("RemoveJobRequest", func() {
		req := &jobapi.SubmitRawJobRequest{
			YamlContent: simpleYml,
			JobName:     "hello",
		}
		mockJobCollector.EXPECT().Inc(gomock.Any(), gomock.Any()).Return(nil).Times(1)
		mockJobStore.EXPECT().Add(gomock.Any(), gomock.Any()).Times(1)
		_, err := gpkafkaServer.SubmitRawJob(context.Background(), req)
		Expect(err).To(Succeed())

		id := jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: simpleJobId}}
		mockJobCollector.EXPECT().Dec(gomock.Any(), gomock.Any()).Return(nil).Times(1)
		mockJobStore.EXPECT().Remove(gomock.Any(), gomock.Any()).Times(1)
		_, err = gpkafkaServer.RemoveJob(context.Background(), &jobapi.RemoveJobRequest{JobIdentifier: &id})
		Expect(err).To(Succeed())
	})

	It("SubmitRawJobRequest & RemoveJob won't be blocked by JobStore error", func() {
		req := &jobapi.SubmitRawJobRequest{
			YamlContent: simpleYml,
			JobName:     "hello",
		}
		mockJobCollector.EXPECT().Inc(gomock.Any(), gomock.Any()).Return(nil).Times(1)
		// Mock returns an error
		mockJobStore.EXPECT().Add(gomock.Any(), gomock.Any()).Return(fmt.Errorf("an error")).Times(1)
		_, err := gpkafkaServer.SubmitRawJob(context.Background(), req)
		Expect(err).To(Succeed())

		id := jobapi.JobIdentifier{Unit: &jobapi.JobIdentifier_JobId{JobId: simpleJobId}}
		mockJobCollector.EXPECT().Dec(gomock.Any(), gomock.Any()).Return(nil).Times(1)
		// Mock returns an error
		mockJobStore.EXPECT().Remove(gomock.Any(), gomock.Any()).Return(nil, fmt.Errorf("an error")).Times(1)
		_, err = gpkafkaServer.RemoveJob(context.Background(), &jobapi.RemoveJobRequest{JobIdentifier: &id})
		Expect(err).To(Succeed())
	})

})
