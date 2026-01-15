package program_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestStateManager(t *testing.T) {
	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	t.Run("creates a new file if the state file does not exist already", func(t *testing.T) {
		var fileCreated bool
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			fileCreated = true
			expected := "test_state.json"
			if filepath.Base(name) != expected {
				t.Errorf("got %v, want %v", name, expected)
			}

			reader, writer, _ := os.Pipe()
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer sm.Cleanup() // nolint

		if !fileCreated {
			t.Errorf("expected file to be created")
		}
	})

	t.Run("stores the contents of the file in memory if it already exists", func(t *testing.T) {
		stateMap := map[string]string{
			"keyA": "valueA",
			"keyB": "valueB",
		}

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			data, _ := json.Marshal(stateMap)
			writer.Write(data) // nolint

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer sm.Cleanup() // nolint

		for key, value := range stateMap {
			res, err := sm.Get(key)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			if res != value {
				t.Errorf("got %s, want %s", res, value)
			}
		}
	})

	t.Run("when fails to get the greenplum utils directory", func(t *testing.T) {
		env := os.Getenv(constants.GPDBBaseHomeEnv)
		_ = os.Setenv(constants.GPDBBaseHomeEnv, "")
		defer func() { _ = os.Setenv(constants.GPDBBaseHomeEnv, env) }()

		expectedErrString := "value for GREENPLUM_BASE_HOME environment variable cannot be empty"
		_, err := program.NewStateManager("test", false)
		if err.Error() != expectedErrString {
			t.Errorf("got %v, want %s", err, expectedErrString)
		}
	})

	t.Run("when fails to open/create the file", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := program.NewStateManager("test", false)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to open the state file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("when fails to decode the file", func(t *testing.T) {
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			writer.WriteString("abc") // nolint
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		var expectedErr *json.SyntaxError
		_, err := program.NewStateManager("test", false)
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to decode the state file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("should be able to store and retrieve the values", func(t *testing.T) {
		tc := map[string]any{
			"keyA": "valueA",
			"keyB": 1234,
			"keyC": 1.234,
			"keyD": true,
		}

		oldState, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		for key, value := range tc {
			err = oldState.Put(key, value)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}

		err = oldState.Close()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		newState, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer newState.Cleanup() // nolint

		for key, value := range tc {
			result, err := newState.Get(key)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			expected := fmt.Sprintf("%v", value)
			if result != expected {
				t.Errorf("got %s, want %s", result, expected)
			}
		}
	})

	t.Run("should be able to store the values during parallel operation", func(t *testing.T) {
		tc := map[string]any{
			"keyA": "valueA",
			"keyB": 1234,
			"keyC": 1.234,
			"keyD": true,
		}

		oldState, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var wg sync.WaitGroup
		for key, value := range tc {
			wg.Add(1)
			go func(key string, value any) {
				defer wg.Done()
				err := oldState.Put(key, value)
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			}(key, value)
		}

		wg.Wait()
		err = oldState.Close()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		newState, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer newState.Cleanup() // nolint

		for key, value := range tc {
			result, err := newState.Get(key)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}

			expected := fmt.Sprintf("%v", value)
			if result != expected {
				t.Errorf("got %s, want %s", result, expected)
			}
		}
	})

	t.Run("should log the operations when enabled", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		sm, err := program.NewStateManager("test", true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer sm.Cleanup() // nolint

		err = sm.Put("key", "oldValue")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		err = sm.Put("key", "newValue")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		err = sm.Delete("key")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Adding key: key and value: oldValue to state file`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Adding key: key and value: newValue to state file`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Deleting key: key from state file`)
	})

	t.Run("should be able to store and retrieve objects", func(t *testing.T) {
		stateFile := "test"
		key := "key"
		object := map[string]string{
			"A": "A",
			"B": "B",
			"C": "C",
			"D": "D",
		}

		oldState, err := program.NewStateManager(stateFile, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		err = oldState.Put(key, object)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		err = oldState.Close()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		newState, err := program.NewStateManager(stateFile, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer newState.Cleanup() // nolint

		var invalidResult map[string]int
		var expectedErr *json.UnmarshalTypeError
		err = newState.GetObject(key, &invalidResult)
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to decode value for key"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}

		var result map[string]string
		err = newState.GetObject(key, &result)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !reflect.DeepEqual(result, object) {
			t.Errorf("got %+v, want %+v", result, object)
		}
	})

	t.Run("should update the value if the key already exists", func(t *testing.T) {
		key := "key"
		oldValue := "oldValue"
		newValue := "newValue"

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer sm.Cleanup() // nolint

		err = sm.Put(key, oldValue)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		value, err := sm.Get(key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if value != oldValue {
			t.Fatalf("got %s, want %s", value, oldValue)
		}

		err = sm.Put(key, newValue)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		value, err = sm.Get(key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if value != newValue {
			t.Fatalf("got %s, want %s", value, oldValue)
		}
	})

	t.Run("should be able to delete a value", func(t *testing.T) {
		key := "key"
		value := "value"

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer sm.Cleanup() // nolint

		err = sm.Put(key, "value")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		result, err := sm.Get(key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if result != value {
			t.Fatalf("got %s, want %s", result, value)
		}

		err = sm.Delete(key)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var expectedErr *program.InvalidKeyError
		_, err = sm.Get(key)
		if !errors.As(err, &expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "no value found for key"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to add a key-value pair", func(t *testing.T) {
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var expectedErr *fs.PathError
		err = sm.Put("key", "value")
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to write state for key"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to encode a key-value pair", func(t *testing.T) {
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var expectedErr *json.UnsupportedValueError
		err = sm.Put("key", math.Inf(0))
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to marshal value for key"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to delete a key-value pair", func(t *testing.T) {
		stateMap := map[string]string{
			"keyA": "valueA",
			"keyB": "valueB",
		}

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			data, _ := json.Marshal(stateMap)
			writer.Write(data) // nolint

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var expectedErr *fs.PathError
		err = sm.Delete("keyA")
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "failed to write to the state file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}

		// Ensure the key still exists in the map
		value, err := sm.Get("keyA")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := stateMap["keyA"]
		if value != expected {
			t.Errorf("got %s, want %s", value, expected)
		}
	})

	t.Run("instance cannot be reused after closing it except for cleanup", func(t *testing.T) {
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		sm, err := program.NewStateManager("test", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		err = sm.Close()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedErr := program.ErrClosed
		err = sm.Put("key", "value")
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		_, err = sm.Get("key")
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		err = sm.Delete("key")
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		err = sm.Cleanup()
		if errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}
	})
}
