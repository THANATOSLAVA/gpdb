package program

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// CloseError represents use after `(*StateManager).Close()` error.
var CloseError = fmt.Errorf("%T instance can't be reused after %[1]T.Close()", (*StateManager)(nil))

// InvalidKeyError is an error type that represents a missing key in the state store.
type InvalidKeyError struct {
	key string
}

func (i *InvalidKeyError) Error() string {
	return fmt.Sprintf("no value found for key %q", i.key)
}

// StateManager manages a key-value state store backed by a JSON file.
// It provides thread-safe operations for storing, retrieving, and deleting key-value pairs.
type StateManager struct {
	mu            sync.RWMutex      // Mutex for synchronizing access to the state store.
	stateStore    map[string]string // In-memory representation of the state store.
	enableLogging bool              // Flag to enable or disable logging.
	fileHandler   *os.File          // File handle for the JSON state file.
	filePath      string            // File path of the JSON state file.
	jsonEncoder   *json.Encoder     // JSON encoder for writing to the state file.
	closed        bool              // Flag to indicate if Close() has been called.
}

// NewStateManager initializes a new StateManager instance.
// It opens or creates a state file, decodes its content into a map, and sets up a JSON encoder.
// The provided filename will be suffixed with '_state.json' and should represent the command name
// for which the state manager is being utilized. For example, if the command is `gpctl init`, the
// filename parameter should be `gpctl_init`, resulting in `gpctl_init_state.json`.
// The state file is stored in the GPDB utils directory.
// If logging is enabled, ensure that gplog is already initialized to avoid a panic.
func NewStateManager(filename string, enableLogging bool) (*StateManager, error) {
	gpUtilsDir, err := greenplum.GetUtilsDir()
	if err != nil {
		return nil, err
	}

	stateFile := filepath.Join(gpUtilsDir, fmt.Sprintf("%s_state.json", filename))
	file, err := utils.System.OpenFile(stateFile, os.O_RDWR|os.O_CREATE, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open the state file %s: %w", stateFile, err)
	}

	stateStore := make(map[string]string)
	decoder := json.NewDecoder(file)
	err = decoder.Decode(&stateStore)
	if err != nil && !errors.Is(err, io.EOF) {
		file.Close() // We purposefully ignore the error as we are not doing any write operation here
		return nil, fmt.Errorf("failed to decode the state file %s: %w", stateFile, err)
	}

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "\t")

	return &StateManager{
		stateStore:    stateStore,
		enableLogging: enableLogging,
		fileHandler:   file,
		filePath:      stateFile,
		jsonEncoder:   encoder,
	}, nil
}

// Put stores a key-value pair in the state store.
// The value can be of any type and is marshaled to a JSON string.
// If writing to the state file fails, the operation is rolled back.
// If the key already exists, the new value will overwrite the previous one.
// This method ensures thread-safe access to the state store.
func (sm *StateManager) Put(key string, value any) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.closed {
		return CloseError
	}

	sm.log(fmt.Sprintf("Adding key: %s and value: %s to state file %s", key, value, sm.filePath))

	var result string
	switch v := value.(type) {
	case string:
		result = v
	default:
		jsonBytes, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("failed to marshal value for key %q: %w", key, err)
		}
		result = string(jsonBytes)
	}

	stateStoreBackup := make(map[string]string)
	maps.Copy(stateStoreBackup, sm.stateStore)
	sm.stateStore[key] = result

	err := sm.write()
	if err != nil {
		maps.Copy(sm.stateStore, stateStoreBackup)
		return fmt.Errorf("failed to write state for key %q: %w", key, err)
	}

	return nil
}

// Get retrieves the value associated with the specified key.
// If the key is not found, an InvalidKeyError is returned.
func (sm *StateManager) Get(key string) (string, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if sm.closed {
		return "", CloseError
	}

	value, ok := sm.stateStore[key]
	if !ok {
		return "", &InvalidKeyError{key: key}
	}

	return value, nil
}

// GetObject retrieves and unmarshals the value for the specified key into the provided object.
// An error is returned if unmarshaling fails or the key does not exist.
func (sm *StateManager) GetObject(key string, object any) error {
	value, err := sm.Get(key)
	if err != nil {
		return err
	}

	err = json.Unmarshal([]byte(value), object)
	if err != nil {
		return fmt.Errorf("failed to decode value for key %q: %w", key, err)
	}

	return nil
}

// Delete removes a key-value pair from the state store.
// If writing to the state file fails, the operation is rolled back.
func (sm *StateManager) Delete(key string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.closed {
		return CloseError
	}

	sm.log(fmt.Sprintf("Deleting key: %s from state file %s", key, sm.filePath))

	stateStoreBackup := make(map[string]string)
	maps.Copy(stateStoreBackup, sm.stateStore)
	delete(sm.stateStore, key)

	err := sm.write()
	if err != nil {
		maps.Copy(sm.stateStore, stateStoreBackup)
		return err
	}

	return nil
}

// Close releases all resources associated with the StateManager.
// It clears the in-memory state store and closes the file handle.
// After calling this method, the StateManager instance becomes unusable for any operations
// except for Cleanup(), which can be used to remove the state file from the filesystem.
// To perform further state management operations, a new StateManager instance must be created.
// Multiple calls to this method will be a no-op.
func (sm *StateManager) Close() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.closed {
		return nil
	}

	if sm.fileHandler != nil {
		err := sm.fileHandler.Close()
		if err != nil {
			return fmt.Errorf("failed to close the state file %s: %w", sm.filePath, err)
		}
	}

	sm.fileHandler = nil
	sm.stateStore = nil
	sm.jsonEncoder = nil
	sm.closed = true

	return nil
}

// Cleanup removes the state file and releases resources.
func (sm *StateManager) Cleanup() error {
	err := sm.Close()
	if err != nil {
		return err
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.log(fmt.Sprintf("Removing state file %s", sm.filePath))

	err = os.Remove(sm.filePath)
	if err != nil {
		return fmt.Errorf("failed to remove the state file %s: %w", sm.filePath, err)
	}

	return nil
}

// write persists the in-memory state store to the state file.
// It truncates the file before writing to ensure old data is removed.
func (sm *StateManager) write() error {
	errPrefix := fmt.Sprintf("failed to write to the state file %s", sm.fileHandler.Name())

	err := sm.fileHandler.Truncate(0)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	_, err = sm.fileHandler.Seek(0, 0)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	err = sm.jsonEncoder.Encode(sm.stateStore)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	return nil
}

// log writes debug messages if logging is enabled.
func (sm *StateManager) log(msg string) {
	if sm.enableLogging {
		gplog.Debug("%s", msg)
	}
}
