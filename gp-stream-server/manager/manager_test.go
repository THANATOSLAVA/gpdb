package manager

import (
	"context"
	"errors"
	"sync"
	"testing"

	"google.golang.org/grpc"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/stretchr/testify/assert"
)

type pesudoJob struct {
	mu                *sync.Mutex
	info              *gpss.JobInfo
	totalAffectedRows int64
	totalRejectedRows int64
	prepareFunc       func() error
	doFunc            func() error
	doFuncCalled      bool
}

func (p *pesudoJob) GetInfo() gpss.JobInfo {
	return *p.info
}

func (p *pesudoJob) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{TotalAffectedRows: p.totalAffectedRows, TotalRejectedRows: p.totalRejectedRows}
}

func (p *pesudoJob) Prepare(ctx context.Context, options interface{}) error {
	if nil != p.prepareFunc {
		return p.prepareFunc()
	}
	return nil
}

func (p *pesudoJob) Do(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	defer func() { p.doFuncCalled = true }()
	var errCh = make(chan error)
	if nil != p.doFunc {
		go func() {
			errCh <- p.doFunc()
		}()
	}
	select {
	case <-ctx.Done():
		return gpss.ErrStoppedByUser
	case e := <-errCh:
		return e
	}
}
func (p *pesudoJob) DryRun(interface{}, grpc.ServerStream) error {
	return nil
}

func addPesudoJob(t *testing.T, jm *Manager, name string, id string) (*jobDesc, *pesudoJob) {
	pJob := &pesudoJob{
		info: &gpss.JobInfo{Name: name, ID: id},
		mu:   &sync.Mutex{},
	}
	_, err := jm.Upsert(context.Background(), pJob)
	assert.NoError(t, err)
	desc, err := jm.getDesc(id)
	assert.NoError(t, err)
	return desc, pJob
}

// used for test only
func (m *Manager) clear() {
	m.jobs = make(map[string]*jobDesc)
	m.jobNames = make(map[string]string)
}

func TestUpsert(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	cases := []struct {
		existJobName        string
		existJobID          string
		existJobStatus      gpss.JobStatus
		anotherExistJobName string

		name string
		id   string

		expectedGot string
		expectedErr error
	}{
		// id doesn't exist, insert a job exists
		{"", "", 0, "", "name0", "id0", "", nil},                      // insert a new job
		{"name1", "idx", 0, "", "name1", "id1", "", ErrJobNameExists}, // name exists

		// id exists, replace successfully
		{"name2", "id2", gpss.JobStatusSubmitted, "", "name2", "id2", "name2", nil}, // submitted status
		{"name3", "id3", gpss.JobStatusStopped, "", "name3", "id3", "name3", nil},   // stopped status
		{"name4", "id4", gpss.JobStatusError, "", "name4", "id4", "name4", nil},     // error status
		{"name44", "id5", gpss.JobStatusError, "", "name5", "id5", "name44", nil},   // name doesn't exist, oldJobName != newJobName

		// id exists, failed to replace
		{"name6", "id6", gpss.JobStatusError, "name61", "name61", "id6", "name6", ErrJobNameExists},   // name exists, oldJobName != newJobName
		{"name7", "id7", gpss.JobStatusRunning, "", "name7", "id7", "name7", ErrJobWithSameIDRunning}, // job is running
	}

	for i, c := range cases {
		jm.clear()
		if c.existJobID != "" {
			// prepare a exist job
			existJob := &pesudoJob{
				info: &gpss.JobInfo{
					Name: c.existJobName,
					ID:   c.existJobID,
				},
			}
			existDesc, err := newJobDesc(existJob, jm.mu)
			assert.NoError(t, err)
			_ = jm.insert(existDesc)
			existDesc.setStatus(c.existJobStatus, "")
		}

		if c.anotherExistJobName != "" {
			// prepare another job
			anothereExistJob := &pesudoJob{
				info: &gpss.JobInfo{
					Name: c.anotherExistJobName,
					ID:   c.anotherExistJobName,
				},
			}
			_, err := jm.Upsert(context.Background(), anothereExistJob)
			assert.NoError(t, err)
		}

		pJob := &pesudoJob{
			info: &gpss.JobInfo{
				Name: c.name,
				ID:   c.id,
			},
		}
		got, gotErr := jm.Upsert(context.Background(), pJob)
		assert.Equal(t, c.expectedErr, gotErr, i)
		assert.Equal(t, c.expectedGot, got, i)
	}

}

func TestPrepare(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	prepareErr := errors.New("prepare")

	cases := []struct {
		id             string
		prepareReturn  error
		originStatus   gpss.JobStatus
		expectedStatus gpss.JobStatus
		expectedErr    error
	}{
		// prepare successfully
		{"id0", nil, gpss.JobStatusStopped, gpss.JobStatusRunning, nil},
		{"id0", nil, gpss.JobStatusError, gpss.JobStatusRunning, nil},
		// job.prepare failed
		{"id0", prepareErr, gpss.JobStatusStopped, gpss.JobStatusStopped, prepareErr},
		// job is running
	}
	for i, c := range cases {
		jm.clear()
		desc, pJob := addPesudoJob(t, jm, c.id, c.id)
		pJob.prepareFunc = func() error {
			return c.prepareReturn
		}
		desc.setStatus(c.originStatus, "")
		got := jm.prepare(context.Background(), desc, nil)
		assert.Equal(t, c.expectedErr, got, i)
		if nil != got {
			if got != ErrJobIsRunning {
				assert.Equal(t, gpss.JobStatusError, desc.getStatus(), i)
			}
		}
	}
}

func TestDoWithoutRetry(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	doErr := errors.New("do")
	cases := []struct {
		id             string
		doReturn       error
		expectedStatus gpss.JobStatus
	}{
		{"id0", nil, gpss.JobStatusSuccess},
		{"id0", doErr, gpss.JobStatusError},
	}
	for i, c := range cases {
		var waitChan = make(chan struct{})
		go func() {
			jm.mu.Lock()
			defer jm.mu.Unlock()
			waitChan <- struct{}{}
		}()
		<-waitChan
		desc, pJob := addPesudoJob(t, jm, c.id, c.id)
		pJob.doFunc = func() error {
			return c.doReturn
		}
		_ = jm.doWithoutRetry(context.Background(), desc)
		assert.Equal(t, c.expectedStatus, desc.getStatus(), i)
	}
}

func TestStop(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	cases := []struct {
		id string
	}{
		{"id0"},
		{"id1"},
		{"id2"},
		{"id3"},
	}

	var mu sync.Mutex
	for _, c := range cases {
		// add and start a job
		desc, _ := addPesudoJob(t, jm, c.id, c.id)
		id := c.id
		wg := &sync.WaitGroup{}
		count := 1000 // race: limit on 8128 simultaneously alive goroutines is exceeded, dying
		wg.Add(count)

		for j := 0; j < count; j++ {
			jj := j

			go func() {
				defer wg.Done()
				_, got := jm.Stop(context.Background(), desc.getID())
				if nil != got {
					mu.Lock()
					defer mu.Unlock()
					assert.Equal(t, false, desc.retryInfo.Enable)
				}
			}()
			go func() {
				if jj&1 == 1 {
					mu.Lock()
					defer mu.Unlock()
					_, _ = jm.Start(context.Background(), id, nil)
				}
			}()
		}
		wg.Wait() // should not be blocked
	}
}

func TestRetryCheck(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	var id, name string
	var ok bool
	id = "id0"
	name = id

	// desc not matched
	desc0, _ := addPesudoJob(t, jm, name, id)
	desc1, _ := addPesudoJob(t, jm, name, id)
	ok = jm.retryCheck(desc0)
	assert.False(t, ok)

	// job is running
	desc1.setStatusRunning()
	//t.Log("case: job is running")
	ok = jm.retryCheck(desc1)
	//t.Log("case: job is running")
	assert.False(t, ok)
}

func TestRetry(t *testing.T) {
	var done = make(chan struct{})
	jm, err := NewManager()
	assert.NoError(t, err)
	desc, pJob := addPesudoJob(t, jm, "id0", "id0")
	// set retry
	desc.retryInfo.Exist = true
	desc.retryInfo.RetryInterval = 2000000000
	desc.retryInfo.MaxRetries = 1
	// job is not called
	assert.False(t, pJob.doFuncCalled)
	// job prepare faild, retry count +1
	pJob.prepareFunc = func() error {
		done <- struct{}{}
		return errors.New("fail to prepare")
	}
	// reset job func
	pJob.mu.Lock()
	pJob.prepareFunc = func() error {
		return nil
	}
	pJob.doFunc = func() error {
		pJob.info.NeedResetRetryTimes = true
		done <- struct{}{}
		return nil
	}
	pJob.mu.Unlock()
	// retry
	jm.retry("id0")
	<-done
	pJob.mu.Lock()
	called := pJob.doFuncCalled
	pJob.mu.Unlock()
	jm.mu.Lock()
	retriedTimes := desc.retryInfo.GetRemainRetryTimes()
	jm.mu.Unlock()
	assert.True(t, called)
	assert.Equal(t, desc.retryInfo.MaxRetries, retriedTimes)
}

func TestDeleteAll(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	cases := []struct {
		id     string
		status gpss.JobStatus
	}{
		// delete successfully
		{"id0", gpss.JobStatusSubmitted},
		{"id1", gpss.JobStatusSubmitted},
		{"id2", gpss.JobStatusError},
		{"id3", gpss.JobStatusStopped},
		// failed to  delete
		{"id4", gpss.JobStatusRunning},
		{"id5", gpss.JobStatusRunning},
	}
	for _, c := range cases {
		desc, _ := addPesudoJob(t, jm, c.id, c.id)
		desc.setStatus(c.status, "")
	}
	resp := jm.DeleteAll(context.Background())
	sList, fList := resp.GetList()
	assert.Equal(t, 4, len(sList))
	assert.Equal(t, 2, len(fList))

	// delete all again
	resp = jm.DeleteAll(context.Background())
	sList, fList = resp.GetList()
	assert.Equal(t, 0, len(sList))
	assert.Equal(t, 2, len(fList))
}

func TestStopAll(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	cases := []struct {
		id     string
		status gpss.JobStatus
	}{
		// stop successfully
		{"id4", gpss.JobStatusRunning},
		{"id5", gpss.JobStatusRunning},

		// failed to stop
		{"id0", gpss.JobStatusSubmitted},
		{"id1", gpss.JobStatusSubmitted},
		{"id2", gpss.JobStatusError},
		{"id3", gpss.JobStatusStopped},
	}
	for _, c := range cases {
		desc, pJob := addPesudoJob(t, jm, c.id, c.id)
		var ch chan struct{}
		pJob.doFunc = func() error {
			<-ch
			return nil
		}
		if gpss.JobStatusRunning != c.status {
			desc.setStatus(c.status, "")
		} else {
			_, _ = jm.Start(context.Background(), c.id, nil)
		}
	}
	resp := jm.StopAll(context.Background())
	sList, fList := resp.GetList()
	assert.Equal(t, 2, len(sList))
	assert.Equal(t, 4, len(fList))
}

func TestDelete(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	cases := []struct {
		nameForAdd  string
		idForAdd    string
		jobNameOrID string
		err         error
	}{
		{"name0", "id0", "id0", nil},
		{"name1", "id1", "id1", nil},
		{"name2", "id2", "id2", ErrJobIsRunning},
	}

	for _, c := range cases {
		desc, _ := addPesudoJob(t, jm, c.nameForAdd, c.idForAdd)
		if ErrJobIsRunning == c.err {
			desc.setStatusRunning()
		}
		_, got := jm.Delete(context.Background(), c.jobNameOrID)
		assert.Equal(t, c.err, got)
	}
}

func TestListBatch(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	defer jm.clear()
	got, err := jm.ListBatch(context.Background())
	assert.NoError(t, err)
	assert.Len(t, got, 0)
	cases := []struct {
		name   string
		status gpss.JobStatus
	}{

		{"name0", gpss.JobStatusRunning},
		{"name1", gpss.JobStatusRunning},
		{"name2", gpss.JobStatusError},
		{"name3", gpss.JobStatusStopped},
		{"name4", gpss.JobStatusSubmitted},
	}
	for _, c := range cases {
		desc, _ := addPesudoJob(t, jm, c.name, c.name)
		desc.setStatus(c.status, "")
	}

	// list all jobs
	got, err = jm.ListBatch(context.Background())
	assert.NoError(t, err)
	assert.Len(t, got, len(cases))

	// list nonexistent jobs
	_, err = jm.ListBatch(context.Background(), "namex", "namey")
	assert.Error(t, ErrJobNotFound, err)
	jm.DeleteAll(context.Background())
	got, err = jm.ListBatch(context.Background())
	assert.NoError(t, err)
	assert.Len(t, got, 2) // 2 running jobs can not be deleted
}

func TestStartAll(t *testing.T) {
	jm, err := NewManager()
	assert.NoError(t, err)
	addPesudoJob(t, jm, "name1", "id1")
	addPesudoJob(t, jm, "name2", "id2")
	jm.StartAll(context.Background())
	j1, err := jm.getDesc("id1")
	assert.NoError(t, err)
	j2, err := jm.getDesc("id2")
	assert.NoError(t, err)
	assert.Equal(t, j1.getStatus(), gpss.JobStatusRunning)
	assert.Equal(t, j2.getStatus(), gpss.JobStatusRunning)
	jm.StopAll(context.Background())
	assert.Equal(t, j1.getStatus(), gpss.JobStatusStopped)
	assert.Equal(t, j2.getStatus(), gpss.JobStatusStopped)
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameJob, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
