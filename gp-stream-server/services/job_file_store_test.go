package services

import (
	"context"
	"io/ioutil"
	"os"
	"path"
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

func TestNewJobFileStore(t *testing.T) {
	dir, err := ioutil.TempDir(os.TempDir(), "job_file_store_test")
	assert.NoError(t, err)
	l := createLogger(t)
	jobStore, err := NewJobFileStore(dir, l)
	assert.NoError(t, err)
	assert.NotNil(t, jobStore)

	// Two job file store on the same directory cannot be created twice
	j2, err := NewJobFileStore(dir, createLogger(t))
	assert.Error(t, err)
	assert.Nil(t, j2)

	// Close the job file store releases the lock
	err = jobStore.Close()
	assert.NoError(t, err)
	jobStore, err = NewJobFileStore(dir, l)
	assert.NoError(t, err)
	assert.NotNil(t, jobStore)

	// Should fail to create job file store on a invalid directory
	tmpFile, err := ioutil.TempFile(os.TempDir(), "invalid_dir")
	assert.NoError(t, err)
	defer func() { _ = tmpFile.Close() }()
	store, err := NewJobFileStore(tmpFile.Name(), l)
	assert.Error(t, err)
	assert.Nil(t, store)
}

func TestClose(t *testing.T) {
	// Close without grabbing lock returns error
	jobStore := JobFileStore{}
	err := jobStore.Close()
	assert.Error(t, err)
}

type addCase struct {
	param         gpss.JobStoreAddRequest
	expectedError string
}

func TestAdd(t *testing.T) {
	cases := []addCase{
		{
			param: gpss.JobStoreAddRequest{
				ID:         "1",
				Name:       "",
				YmlContent: nil,
			},
		},
		{
			param: gpss.JobStoreAddRequest{
				ID:         "2",
				Name:       "bbb",
				YmlContent: make([]byte, 0),
			},
		},
		{
			param: gpss.JobStoreAddRequest{
				ID:         "3",
				Name:       "bbb",
				YmlContent: []byte("42"),
			},
		},
		{
			param: gpss.JobStoreAddRequest{
				ID:         "",
				Name:       "bbb",
				YmlContent: []byte("42"),
			},
			expectedError: errEmptyJobId.Error(),
		},
	}
	for _, c := range cases {
		checkAddResult(t, &c)
	}
}

func TestSetStatus(t *testing.T) {
	ctx := context.Background()
	jobStore := createTestFileStore(t)
	err := jobStore.Add(ctx, &gpss.JobStoreAddRequest{
		ID:         "dummy",
		Name:       "b",
		YmlContent: []byte("42"),
	})
	assert.NoError(t, err)
	ret, err := jobStore.List(ctx)
	assert.NoError(t, err)
	assert.Len(t, ret.Entities, 1)
	// Initial status should be 0
	assert.Equal(t, ret.Entities[0].StatusCode, 0)

	// Set the status to 1
	err = jobStore.SetStatus(ctx, &gpss.JobStoreSetStatusRequest{
		ID:   "dummy",
		Code: 1,
	})
	assert.NoError(t, err)
	ret, err = jobStore.List(ctx)
	assert.NoError(t, err)
	assert.Len(t, ret.Entities, 1)
	assert.Equal(t, ret.Entities[0].StatusCode, 1)
	// SetStatus again overwrite the original status
	err = jobStore.SetStatus(ctx, &gpss.JobStoreSetStatusRequest{
		ID:   "dummy",
		Code: 2,
	})
	assert.NoError(t, err)
	ret, err = jobStore.List(ctx)
	assert.NoError(t, err)
	assert.Len(t, ret.Entities, 1)
	assert.Equal(t, ret.Entities[0].StatusCode, 2)
}

func TestRemove(t *testing.T) {
	ctx := context.Background()
	jobStore := createTestFileStore(t)
	err := jobStore.Add(ctx, &gpss.JobStoreAddRequest{
		ID:         "dummy",
		Name:       "b",
		YmlContent: []byte("42"),
	})
	assert.NoError(t, err)

	// Remove with a non-exist job id. It is a successful operation
	result, err := jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{IDs: []string{"no_exist"}})
	assert.NoError(t, err)
	assert.Equal(t, result, &gpss.JobStoreRemoveResponse{
		RemovedIDs: []string{"no_exist"},
		FailedIDs:  []string{},
	})

	// Remove with a valid job id
	result, err = jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{IDs: []string{"dummy"}})
	assert.NoError(t, err)
	assert.Equal(t, result, &gpss.JobStoreRemoveResponse{
		RemovedIDs: []string{"dummy"},
		FailedIDs:  []string{},
	})

	// Remove all. If an individual job cannot be removed, it shouldn't block other removal.
	// Add job dummy1
	err = jobStore.Add(ctx, &gpss.JobStoreAddRequest{
		ID:         "dummy1",
		Name:       "b",
		YmlContent: []byte("42"),
	})
	assert.NoError(t, err)
	// Add job dummy2
	err = jobStore.Add(ctx, &gpss.JobStoreAddRequest{
		ID:         "dummy2",
		Name:       "b",
		YmlContent: []byte("42"),
	})
	assert.NoError(t, err)
	// Create a dir under the job dir. The removal will fail since the dir is not empty.
	err = os.Mkdir(path.Join(jobStore.dir, "dummy2", "ANonSenseDir"), 0755)
	assert.NoError(t, err)
	// Add job dummy3
	err = jobStore.Add(ctx, &gpss.JobStoreAddRequest{
		ID:         "dummy3",
		Name:       "b",
		YmlContent: []byte("42"),
	})
	assert.NoError(t, err)
	err = jobStore.SetStatus(ctx, &gpss.JobStoreSetStatusRequest{
		ID:   "dummy3",
		Code: 1,
	})
	assert.NoError(t, err)
	// Remove all
	result, err = jobStore.Remove(ctx, &gpss.JobStoreRemoveRequest{
		IDs: []string{"dummy1"},
		All: true,
	})

	assert.NoError(t, err)
	assert.Equal(t, result, &gpss.JobStoreRemoveResponse{
		RemovedIDs: []string{"dummy1", "dummy3"},
		FailedIDs:  []string{"dummy2"},
	})

	// List should return the failed one only
	ret, err := jobStore.List(ctx)
	assert.NoError(t, err)
	assert.Len(t, ret.Entities, 1)
	assert.Equal(t, ret.Entities[0].ID, "dummy2")
}

func TestPseudoJobStore(t *testing.T) {
	jobStore := NewPseudoJobStore()
	err := jobStore.Add(context.Background(), nil)
	assert.NoError(t, err)
	_, err = jobStore.Remove(context.Background(), nil)
	assert.NoError(t, err)
	_, err = jobStore.List(context.Background())
	assert.NoError(t, err)
	err = jobStore.SetStatus(context.Background(), nil)
	assert.NoError(t, err)
}

func createTestFileStore(t *testing.T) *JobFileStore {
	dir, err := ioutil.TempDir(os.TempDir(), "job_file_store_test")
	assert.NoError(t, err)
	jobStore, err := NewJobFileStore(dir, createLogger(t))
	assert.NoError(t, err)
	assert.NotNil(t, jobStore)
	return jobStore
}

func checkAddResult(t *testing.T, c *addCase) {
	param := &c.param
	ctx := context.Background()
	jobStore := createTestFileStore(t)
	defer func() {
		err := jobStore.Close()
		assert.NoError(t, err)
	}()
	// Add the job
	err := jobStore.Add(ctx, param)
	if len(c.expectedError) > 0 {
		assert.EqualError(t, err, c.expectedError)
		return
	}
	assert.NoError(t, err)
	// Check the job is in the store
	jobs, err := jobStore.List(ctx)
	assert.NoError(t, err)
	assert.Len(t, jobs.Entities, 1)
	ymlContent := make([]byte, 0)
	if param.YmlContent != nil {
		ymlContent = param.YmlContent
	}
	entity := gpss.NewJobEntity(param.ID, param.Name, ymlContent, 0)
	assert.Equal(t, jobs.Entities[0], *entity)
}

func createLogger(t *testing.T) *logrus.Logger {
	var logOptions = &LoggerOption{ProgramName: gpss.ProgramNameJobStoreTest, Dir: "./"}
	l, err := NewLogger(DisableRotate(logOptions))
	assert.NoError(t, err)
	return l
}
