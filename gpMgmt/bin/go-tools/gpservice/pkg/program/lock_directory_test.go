package program_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestNewLockDir(t *testing.T) {
	testhelper.SetupTestLogger()

	baseDir, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	config := testutils.CreateDummyServiceConfig(t)
	config.GPDBBaseDir = baseDir

	cmd := &cobra.Command{
		Use: "test",
	}

	t.Run("successfully creates and removes a new lock directory", func(t *testing.T) {
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return json.Marshal(config)
		}
		defer utils.ResetSystemFunctions()

		result, err := program.NewLockDir(cmd)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_, err = os.Stat(filepath.Join(result.DirPath))
		if err != nil {
			t.Errorf("expected lock directory to be created")
		}

		err = result.Remove()
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("when the PID is already running", func(t *testing.T) {
		var called bool
		utils.System.ReadFile = func(name string) ([]byte, error) {
			if !called {
				called = true
				return json.Marshal(config)
			}

			return []byte(fmt.Sprint(os.Getpid())), nil
		}
		defer utils.ResetSystemFunctions()

		_, err := program.NewLockDir(cmd)

		expectedErrString := fmt.Sprintf("lockfile .*/pid indicates that an instance of %s is already running with PID %d. If this is not the case, remove the lockfile directory at .*",
			cmd.CommandPath(), os.Getpid())
		testutils.MatchString(t, expectedErrString, err.Error())
	})

	t.Run("when fails read the gpservice configuration", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte{}, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := program.NewLockDir(cmd)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := fmt.Sprintf("creating lock directory for %s:", cmd.CommandPath())
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("when fails to create the lock directory", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return json.Marshal(config)
		}
		utils.System.Create = func(name string) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := program.NewLockDir(cmd)
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := fmt.Sprintf("creating lock directory for %s:", cmd.CommandPath())
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})
}
