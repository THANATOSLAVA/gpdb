package services

import (
	"context"
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pkg/errors"
	"io/ioutil"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// JobFileStore implements JobStoreService by storing information in the file system.
type JobFileStore struct {
	// Directory to store the jobs
	dir string
	// The lock file to ensure only one store instance bind to the specific directory
	lockFile *os.File
	// For logging
	logger gpss.Logger
}

const (
	lockFileName       = "lock"
	configFileName     = "config.yml"
	nameFileName       = "name"
	statusCodeFileName = "status_code"
	// DefaultDirName is the default file job store directory
	DefaultDirName = gpss.ProgramNameGpss
)

var (
	errEmptyJobId = errors.New("job with an empty ID cannot be added")
)

// NewJobFileStore creates a new JobFileStore instance on the given directory.
// If the dir is empty, the default path will be used.
// An error will be returned if there is any other store instance is using the same directory.
func NewJobFileStore(dir string, logger gpss.Logger) (*JobFileStore, error) {
	if logger == nil {
		return nil, errors.New("a valid logger is needed to create JobFileStore")
	}
	if len(dir) == 0 {
		logger.Infof(
			"Default directory '$HOME/%s' will be used for JobStore. Set 'JobStore.File.Directory' in the config if necessary.",
			DefaultDirName)
		usr, err := user.Current()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(usr.HomeDir, DefaultDirName)
	}

	err := os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		return nil, err
	}

	store := JobFileStore{dir: dir, logger: logger}
	err = store.lock()
	if err != nil {
		return nil, err
	}
	return &store, nil
}

// Add adds the given job with its yaml config to the file store.
func (store *JobFileStore) Add(_ context.Context, req *gpss.JobStoreAddRequest) error {
	if len(req.ID) == 0 {
		return errEmptyJobId
	}
	// Create the directory for this job id
	dir := filepath.Join(store.dir, req.ID)
	err := os.MkdirAll(dir, os.ModePerm)
	if err != nil {
		return errors.Wrapf(err, "failed to create directory %s", dir)
	}
	err = store.write(req.ID, configFileName, req.YmlContent)
	if err != nil {
		return errors.Wrapf(err, "failed to write yml config for %s", req.ID)
	}
	err = store.write(req.ID, nameFileName, []byte(req.Name))
	if err != nil {
		return errors.Wrapf(err, "failed to write name file for %s, content: '%s'", req.ID, req.Name)
	}
	return nil
}

// Remove removes the job with the given IDs from file store.
func (store *JobFileStore) Remove(
	_ context.Context, req *gpss.JobStoreRemoveRequest) (result *gpss.JobStoreRemoveResponse, err error) {
	var toRemove []string
	if !req.All {
		toRemove = req.IDs
	} else {
		// remove all jobs
		toRemove = make([]string, 0)
		var items []os.FileInfo
		items, err = ioutil.ReadDir(store.dir)
		if err != nil {
			return
		}
		for _, item := range items {
			if !item.IsDir() {
				continue
			}
			toRemove = append(toRemove, item.Name())
		}
	}
	result = &gpss.JobStoreRemoveResponse{}
	result.RemovedIDs = make([]string, 0)
	result.FailedIDs = make([]string, 0)
	for _, id := range toRemove {
		if e := store.remove(id); e != nil {
			result.FailedIDs = append(result.FailedIDs, id)
			store.logger.Errorf("failed to remove job '%s' from store. Error: %v", id, e)
		} else {
			result.RemovedIDs = append(result.RemovedIDs, id)
		}
	}
	return
}

// SetStatus saves the job status into the file store.
func (store *JobFileStore) SetStatus(_ context.Context, req *gpss.JobStoreSetStatusRequest) error {
	return store.write(req.ID, statusCodeFileName, []byte(fmt.Sprintf("%d", req.Code)))
}

// List returns all the jobs in the file store. If an error happens during reading the file store entry, the errored
// JobEntity field will be empty. But the ID is guaranteed to be set in every JobEntity.
func (store *JobFileStore) List(_ context.Context) (*gpss.JobStoreListResponse, error) {
	ret := make([]gpss.JobEntity, 0)
	items, err := ioutil.ReadDir(store.dir)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !item.IsDir() {
			continue
		}
		id := item.Name()
		entity, e := store.readJob(id)
		if e != nil {
			store.logger.Errorf("Failed to read stored job '%s'. %v", id, e)
		}
		// Still append the entity. The submit request will be nil. It is the caller's responsibility to handle it.
		ret = append(ret, entity)
	}
	return &gpss.JobStoreListResponse{Entities: ret}, nil
}

// Close closes this JobFileStore instance. The lock will be released.
func (store *JobFileStore) Close() error {
	err := store.unlock()
	if err != nil {
		return err
	}
	// Clear the struct to avoid it being reused after close
	store.dir = ""
	store.lockFile = nil
	return nil
}

func (store *JobFileStore) readJob(id string) (gpss.JobEntity, error) {
	var err error
	entity := *gpss.NewJobEntity(id, "", nil, 0)
	entity.ID = id
	// Read yml config
	entity.YmlContent, err = store.read(id, configFileName)
	if err != nil {
		err = errors.Wrapf(err, "failed to load config file for %s", id)
		return entity, err
	}

	// Read status
	entity.StatusCode, err = store.readStatusCode(id)
	if err != nil {
		err = errors.Wrapf(err, "failed to load status file for %s", id)
		return entity, err
	}

	// Read name
	var name []byte
	name, err = store.read(id, nameFileName)
	if err != nil {
		err = errors.Wrapf(err, "failed to load name file for %s", id)
		return entity, err
	}
	entity.Name = string(name)

	return entity, err
}

func (store *JobFileStore) readStatusCode(id string) (int, error) {
	dir := filepath.Join(store.dir, id)
	path := filepath.Join(dir, statusCodeFileName)
	stat, err := os.Stat(path)
	if err != nil && os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	// Max int 9223372036854775807
	if stat.Size() <= 0 || stat.Size() > 19 {
		return 0, errors.Errorf("job status file might be corrupted. stat: %v", stat)
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	bytes := make([]byte, stat.Size())
	_, err = f.Read(bytes)
	if err != nil {
		return 0, err
	}

	errMsg := "job status file might be corrupted. file content: %v"
	str := string(bytes)
	code, err := strconv.Atoi(str)
	if err != nil {
		return 0, errors.Errorf(errMsg, bytes)
	}

	return code, nil
}

func (store *JobFileStore) write(id string, fileName string, content []byte) error {
	dir := filepath.Join(store.dir, id)
	path := filepath.Join(dir, fileName)
	stF, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer func() { _ = stF.Close() }()
	_, err = stF.Write(content)
	if err != nil {
		return err
	}
	return nil
}

func (store *JobFileStore) read(id string, fileName string) ([]byte, error) {
	dir := filepath.Join(store.dir, id)
	path := filepath.Join(dir, fileName)
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	stat, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	bytes := make([]byte, stat.Size())
	_, err = f.Read(bytes)
	if err != nil {
		return nil, err
	}
	return bytes, nil
}

func (store *JobFileStore) remove(id string) error {
	dir := filepath.Join(store.dir, id)
	files, err := ioutil.ReadDir(dir)
	if os.IsNotExist(err) {
		store.logger.Debugf("JobFileStore.Remove() is called on a non-existing directory '%s'", dir)
		return nil
	}
	if err != nil {
		return errors.Wrapf(err, "failed to remove job '%s'", id)
	}
	empty := true
	for _, f := range files {
		if !f.IsDir() &&
			(f.Name() == statusCodeFileName || f.Name() == configFileName || f.Name() == nameFileName) {
			p := filepath.Join(dir, f.Name())
			err = os.Remove(p)
			if err != nil {
				return errors.Wrapf(err, "failed to remove job file '%s'", p)
			}
		} else {
			empty = false
		}
	}
	if !empty {
		return errors.Errorf("job dir '%s' is not empty, cannot be removed", dir)
	}
	err = os.Remove(dir)
	if err != nil {
		return errors.Wrapf(err, "failed to remove job dir '%s'", dir)
	}
	return nil
}

func (store *JobFileStore) lock() error {
	// create lock file
	path := filepath.Join(store.dir, lockFileName)
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return err
	}
	store.lockFile = file

	// lock
	err = syscall.Flock(int(store.lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		err = errors.Wrapf(err, "cannot obtain lock on '%s'", path)
	}
	return err
}

func (store *JobFileStore) unlock() error {
	path := filepath.Join(store.dir, lockFileName)
	if store.lockFile == nil {
		return errors.Errorf("lock file '%s' has not been created", path)
	}
	err := syscall.Flock(int(store.lockFile.Fd()), syscall.LOCK_UN)
	if err != nil {
		err = errors.Wrapf(err, "cannot release lock on '%s'", path)
	}
	_ = store.lockFile.Close()
	return err
}

// PseudoJobStore is the dummy implementation of JobStore
type PseudoJobStore struct{}

// NewPseudoJobStore creates a new PseudoJobStore instance.
func NewPseudoJobStore() *PseudoJobStore {
	return &PseudoJobStore{}
}

// Add is a dummy implementation.
func (*PseudoJobStore) Add(context.Context, *gpss.JobStoreAddRequest) error {
	return nil
}

// Remove is a dummy implementation and always returns with an empty results set.
func (*PseudoJobStore) Remove(context.Context, *gpss.JobStoreRemoveRequest) (rsp *gpss.JobStoreRemoveResponse, err error) {
	rsp = &gpss.JobStoreRemoveResponse{
		RemovedIDs: make([]string, 0),
		FailedIDs:  make([]string, 0),
	}
	return
}

// SetStatus is a dummy implementation.
func (*PseudoJobStore) SetStatus(context.Context, *gpss.JobStoreSetStatusRequest) error {
	return nil
}

// List is a dummy implementation and always returns an empty result set.
func (*PseudoJobStore) List(context.Context) (*gpss.JobStoreListResponse, error) {
	return &gpss.JobStoreListResponse{}, nil
}
