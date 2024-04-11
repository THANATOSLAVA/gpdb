package cluster

import (
	"context"
	"errors"
	"os"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"google.golang.org/grpc"
)

var _ = Describe("ClusterManagerTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
	)
	BeforeEach(func() {
		if !isEtcdInstalled() {
			Skip("etcd is unavailable, skip tests")
			return
		}
		clearKeys()
		ctx, cancelFunc = context.WithCancel(context.Background())
	})
	AfterEach(func() {
		cancelFunc()
	})
	It("cluster manager test", func() {
		config := &common.Config{Cluster: &common.ClusterConfig{Id: "dev"}}
		instance, err := NewInstance(config)
		Expect(err).NotTo(HaveOccurred())
		defer instance.Destroy()
		manager := NewManager(instance.Etcd, instance.Path)

		// no jobs now
		jobs, err := manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(jobs)).To(Equal(0))

		bs1, err := os.ReadFile(getTestDataPath("simple_kafka_job_topic_t1.yml"))
		Expect(err).NotTo(HaveOccurred())
		bs2, err := os.ReadFile(getTestDataPath("simple_kafka_job_topic_t2.yml"))
		Expect(err).NotTo(HaveOccurred())

		// submit a job
		job1 := &testJob{Info: gpss.JobInfo{
			ID:   "job-id-1",
			Name: "job-name-1",
			Type: gpss.JobTypeForeignSourceS3,
			Yaml: bs1,
		}}

		old, err := manager.Upsert(ctx, job1)
		Expect(err).NotTo(HaveOccurred())
		Expect(old).To(BeEmpty())

		// there is 1 job now
		jobs, err = manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(jobs)).To(Equal(1))
		Expect(jobs[0].Id).To(Equal(job1.Info.ID))
		Expect(jobs[0].Name).To(Equal(job1.Info.Name))
		Expect(jobs[0].Status).To(Equal(int(gpss.JobStatusSubmitted)))
		Expect(jobs[0].Type).To(Equal(int(gpss.JobTypeForeignSourceS3)))
		Expect(jobs[0].Content).To(Equal(string(job1.Info.Yaml)))

		// list with wrong id/name
		_, err = manager.List(ctx, "xyz")
		Expect(err).To(Equal(errors.New("job not found in job manager")))

		// list with id
		r1, err := manager.List(ctx, job1.Info.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(r1.Job.GetInfo().ID).To(Equal(job1.Info.ID))
		Expect(r1.Job.GetInfo().Name).To(Equal(job1.Info.Name))

		// list with name
		r2, err := manager.List(ctx, job1.Info.Name)
		Expect(err).NotTo(HaveOccurred())
		Expect(r2.Job.GetInfo().ID).To(Equal(job1.Info.ID))
		Expect(r2.Job.GetInfo().Name).To(Equal(job1.Info.Name))

		// update job
		job2 := &testJob{Info: gpss.JobInfo{
			ID:   "job-id-1",
			Name: "job-name-2",
			Type: gpss.JobTypeForeignSourceS3,
			Yaml: bs2,
		}}
		old, err = manager.Upsert(ctx, job2)
		Expect(err).NotTo(HaveOccurred())
		// old name is job1's name
		Expect(old).To(Equal(job1.Info.Name))
		// there is still 1 job now
		jobs, err = manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(len(jobs)).To(Equal(1))
		Expect(jobs[0].Id).To(Equal(job2.Info.ID))
		Expect(jobs[0].Name).To(Equal(job2.Info.Name))
		Expect(jobs[0].Status).To(Equal(int(gpss.JobStatusSubmitted)))
		Expect(jobs[0].Type).To(Equal(int(gpss.JobTypeForeignSourceS3)))
		Expect(jobs[0].Content).To(Equal(string(job2.Info.Yaml)))

		// try to submit a job with conflict name
		_, err = manager.Upsert(ctx, &testJob{Info: gpss.JobInfo{
			ID:   "conflict-job",
			Name: "job-name-2",
			Type: gpss.JobTypeForeignSourceS3,
			Yaml: bs2,
		}})
		Expect(err).To(HaveOccurred())
		// should report job with same name already exists
		Expect(err).To(Equal(errors.New("a job with same name already exists")))

		// insert with another id
		_, _ = manager.Upsert(ctx, &testJob{Info: gpss.JobInfo{
			ID:   "job-id-100",
			Name: "job-name-100",
			Type: gpss.JobTypeForeignSourceS3,
			Yaml: bs2,
		}})
		jobs, err = manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		// there are 2 jobs now
		Expect(len(jobs)).To(Equal(2))

		// start job2
		_, err = manager.Start(ctx, job2.Info.ID, nil)
		Expect(err).NotTo(HaveOccurred())

		// start again
		_, err = manager.Start(ctx, job2.Info.Name, nil)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Equal("current job status:JobStatusPending, can't start"))

		// status should be pending
		lr, err := manager.List(ctx, job2.Info.ID)
		Expect(err).NotTo(HaveOccurred())
		Expect(lr.SD.Status).To(Equal(gpss.JobStatusPending))

		// wait job2 stopped in another goroutine
		type waitResponse struct {
			response gpss.ListResponse
			err      error
		}
		waitCh := make(chan waitResponse)
		go func() {
			waitCtx, waitCancel := context.WithTimeout(ctx, 500*time.Millisecond)
			defer waitCancel()
			wr, err := manager.Wait(waitCtx, job2.Info.Name)
			waitCh <- waitResponse{response: wr, err: err}
			select {
			case <-waitCtx.Done():
				waitCh <- waitResponse{response: wr, err: errors.New("timeout when wait job2")}
			default:
				waitCh <- waitResponse{response: wr, err: err}
			}
			close(waitCh)
		}()

		// stop
		_, err = manager.Stop(ctx, job2.Info.Name)
		Expect(err).NotTo(HaveOccurred())
		for wr := range waitCh {
			Expect(wr.err).NotTo(HaveOccurred())
			Expect(wr.response.SD.Status).To(Equal(gpss.JobStatusStopped))
		}

		// status should be stopped
		lr, err = manager.List(ctx, job2.Info.Name)
		Expect(err).NotTo(HaveOccurred())
		Expect(lr.SD.Status).To(Equal(gpss.JobStatusStopped))

		_, err = manager.Delete(ctx, job2.Info.Name)
		Expect(err).NotTo(HaveOccurred())
		jobs, err = manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		// there is 1 job now
		Expect(len(jobs)).To(Equal(1))

		_ = manager.DeleteAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		jobs, err = manager.queryAll(ctx)
		Expect(err).NotTo(HaveOccurred())
		// there are no jobs now
		Expect(len(jobs)).To(Equal(0))
	})
})

type testJob struct {
	Info             gpss.JobInfo
	Status           int
	StatusUpdateTime int64
	Message          string
}

func (s *testJob) GetInfo() gpss.JobInfo {
	return s.Info
}

func (s *testJob) Prepare(_ context.Context, _ interface{}) error {
	panic("simple job does not support method: Prepare")
}

func (s *testJob) Do(_ context.Context) error {
	panic("simple job does not support method: Do")
}

func (s *testJob) DryRun(_ interface{}, _ grpc.ServerStream) error {
	panic("simple job does not support method: DryRun")
}

func (s *testJob) GetJobExecSummary() gpss.JobExecSummary {
	panic("simple job does not support method: GetJobExecSummary")
}
