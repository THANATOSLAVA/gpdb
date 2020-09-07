package controller

import (
	"context"
	"fmt"

	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/kafkaload"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/server/job"
	mock "github.com/pivotal/gp-stream-server/tests"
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

		gpkafkaServer = NewGpkafkaServer(nil, nil, mockJobCollectService)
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
