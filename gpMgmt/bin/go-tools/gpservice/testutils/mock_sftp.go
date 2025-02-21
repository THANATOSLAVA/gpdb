package testutils

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/pkg/sftp"
)

// MockFS represents a mock file system used for testing purposes.
// It implments the 4 SFTP server request handlers.
type MockFS struct {
	testHandler *testing.T // The testing.T object used for assertions and logging.
	baseDir     string     // The base directory for the mock file system.
	err         error      // The error to be returned by file system operations.
	mu          sync.Mutex // Mutex for synchronizing access to the mock file system.
}

// NewMockFS creates a new instance of MockFS.
// The function initializes the testHandler field with the provided testing.T object
// and sets the baseDir field to a temporary directory created by t.TempDir().
func NewMockFS(t *testing.T) *MockFS {
	return &MockFS{
		testHandler: t,
		baseDir:     t.TempDir(),
	}
}

// NewMockSFTPHandler creates a new instance of the MockSFTPHandler with the given MockFS handler.
// It returns an sftp.Handlers object that uses the provided handler for all SFTP file operations.
func NewMockSFTPHandler(handler *MockFS) sftp.Handlers {
	return sftp.Handlers{FileGet: handler, FilePut: handler, FileCmd: handler, FileList: handler}
}

// SetError sets the error to be returned by the MockFS instance.
func (m *MockFS) SetError(err error) {
	m.err = err
}

// getFilePath returns the absolute file path by joining the base directory and the provided file path.
// This makes sure that all the file operations are happening inside the base directory
func (m *MockFS) getFilePath(filePath string) string {
	return filepath.Join(m.baseDir, filePath)
}

// Fileread implments the sftp FileGet server request handler
func (m *MockFS) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.err != nil {
		return nil, m.err
	}

	return os.Open(m.getFilePath(r.Filepath))
}

// Filewrite implments the sftp FilePut server request handler
func (m *MockFS) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.err != nil {
		return nil, m.err
	}

	return os.Create(m.getFilePath(r.Filepath))
}

// Filecmd implments the sftp FileCmd server request handler
func (m *MockFS) Filecmd(r *sftp.Request) error {
	action := r.Method
	switch action {
	case "Mkdir":
		return os.MkdirAll(m.getFilePath(r.Filepath), 0777)
	default:
		return errors.New("not implemented")
	}
}

// Filelist implments the sftp FileList server request handler
func (m *MockFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	action := r.Method
	switch action {
	case "Stat":
		return nil, os.ErrNotExist
	default:
		return nil, errors.New("not implemented")
	}
}

// CreateDir creates a directory with the specified name and permissions
// inside the base directory of the mock file system
func (m *MockFS) CreateDir(name string, perm os.FileMode) {
	m.testHandler.Helper()

	err := os.MkdirAll(m.getFilePath(name), perm)
	if err != nil {
		m.testHandler.Fatalf("unexepected error: %v", err)
	}
}

func (m *MockFS) AssertFileContent(filepath string, expected string) {
	m.testHandler.Helper()

	content, err := os.ReadFile(m.getFilePath(filepath))
	if err != nil {
		m.testHandler.Fatalf("unexepected error: %v", err)
	}

	if string(content) != expected {
		m.testHandler.Errorf("got %s, want %s", string(content), expected)
	}
}

func (m *MockFS) FileExists(filepath string) bool {
	m.testHandler.Helper()

	_, err := os.Stat(m.getFilePath(filepath))
	if err == nil {
		return true
	} else if errors.Is(err, fs.ErrNotExist) {
		return false
	} else {
		m.testHandler.Fatalf("unexepected error: %v", err)
	}

	return false
}
