package agent_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/agent"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func init() {
	exectest.RegisterMains()
}

func TestStartSegment(t *testing.T) {
	testhelper.SetupTestLogger()

	agentServer := agent.New(agent.Config{
		GpHome: "gpHome",
	})

	request := &idl.StartSegmentRequest{
		DataDir: "gpseg",
		Wait:    true,
		Timeout: 60,
		Options: "",
		EnvVars: map[string]string{},
	}

	t.Run("successfully starts the segment", func(t *testing.T) {
		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true
			expectedUtility := "gpHome/bin/pg_ctl"
			if utility != expectedUtility {
				t.Fatalf("got %s, want %s", utility, expectedUtility)
			}

			expectedArgs := []string{"start", "--pgdata", "gpseg", "--timeout", "60", "-w", "--log", "gpseg/pg_log/startup.log"}
			if !reflect.DeepEqual(args, expectedArgs) {
				t.Fatalf("got %+v, want %+v", args, expectedArgs)
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StartSegment(context.Background(), request)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})

	t.Run("returns appropriate error when it fails", func(t *testing.T) {
		utils.System.ExecCommandContext = exectest.NewCommandContext(exectest.Failure)
		defer utils.ResetSystemFunctions()

		expectedErrPrefix := "executing pg_ctl start:"
		_, err := agentServer.StartSegment(context.Background(), request)
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %v", err, expectedErrPrefix)
		}
	})

	t.Run("passes environment variables to pg_ctl command", func(t *testing.T) {
		requestWithEnvVars := &idl.StartSegmentRequest{
			DataDir: "gpseg",
			Wait:    true,
			Timeout: 60,
			Options: "",
			EnvVars: map[string]string{
				"MASTER_DATA_DIRECTORY": "gpseg",
			},
		}

		var pgCtlCalled bool
		var capturedCmd *exec.Cmd

		// Override System.ExecCommandContext to capture the command and return a successful mock
		utils.System.ExecCommandContext = func(ctx context.Context, name string, arg ...string) *exec.Cmd {
			pgCtlCalled = true

			// Verify the command structure
			expectedUtility := "gpHome/bin/pg_ctl"
			if name != expectedUtility {
				t.Fatalf("got %s, want %s", name, expectedUtility)
			}

			// Create a mock command that will succeed and store it so we can inspect it later
			cmd := exectest.NewCommandContext(exectest.Success)(ctx, name, arg...)
			capturedCmd = cmd
			return cmd
		}
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StartSegment(context.Background(), requestWithEnvVars)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}

		// Verify environment variables are present
		capturedEnv := capturedCmd.Env
		envMap := make(map[string]string)
		for _, env := range capturedEnv {
			parts := strings.SplitN(env, "=", 2)
			if len(parts) == 2 {
				envMap[parts[0]] = parts[1]
			}
		}

		expectedEnvVars := map[string]string{
			"MASTER_DATA_DIRECTORY": "gpseg",
		}

		for key, expectedValue := range expectedEnvVars {
			if actualValue, exists := envMap[key]; !exists {
				t.Fatalf("expected environment variable %s to be set", key)
			} else if actualValue != expectedValue {
				t.Fatalf("expected environment variable %s to be %s, got %s", key, expectedValue, actualValue)
			}
		}
	})

	t.Run("returns nil and skips pg_ctl when segment already running", func(t *testing.T) {
		tempDir := t.TempDir()
		pidFile := filepath.Join(tempDir, constants.PostmasterPidFile)
		// Use current process pid so CheckPid returns true
		content := fmt.Sprintf("%d\n%s\n1234567890\n7000\n", os.Getpid(), tempDir)
		if err := os.WriteFile(pidFile, []byte(content), 0644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}

		req := &idl.StartSegmentRequest{DataDir: tempDir, Wait: true, Timeout: 60, Options: "", EnvVars: map[string]string{}}
		pgCtlCalled := false
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StartSegment(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if pgCtlCalled {
			t.Fatal("expected pg_ctl not to be called when segment already running")
		}
	})

	t.Run("removes stale postmaster.pid and starts segment", func(t *testing.T) {
		tempDir := t.TempDir()
		pidFile := filepath.Join(tempDir, constants.PostmasterPidFile)
		// Use a pid that is not running (very high number)
		if err := os.WriteFile(pidFile, []byte("999999999\n"+tempDir+"\n1234567890\n7000\n"), 0644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}

		req := &idl.StartSegmentRequest{DataDir: tempDir, Wait: true, Timeout: 60, Options: "", EnvVars: map[string]string{}}
		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StartSegment(context.Background(), req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !pgCtlCalled {
			t.Fatal("expected pg_ctl to be called after removing stale postmaster.pid")
		}
		if _, err := os.Stat(pidFile); err == nil {
			t.Error("stale postmaster.pid should have been removed")
		}
	})

	t.Run("returns error when stale postmaster.pid exists but Remove fails", func(t *testing.T) {
		tempDir := t.TempDir()
		pidFile := filepath.Join(tempDir, constants.PostmasterPidFile)
		if err := os.WriteFile(pidFile, []byte("999999999\n\n\n7000\n"), 0644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}
		origRemove := utils.System.Remove
		utils.System.Remove = func(name string) error { return os.ErrPermission }
		defer func() { utils.System.Remove = origRemove }()

		req := &idl.StartSegmentRequest{DataDir: tempDir, Wait: true, Timeout: 60, Options: "", EnvVars: map[string]string{}}
		_, err := agentServer.StartSegment(context.Background(), req)
		if err == nil {
			t.Fatal("expected error when Remove fails")
		}
		if !strings.Contains(err.Error(), "Could not remove file") {
			t.Errorf("expected error to contain 'Could not remove file', got %q", err.Error())
		}
	})

	t.Run("returns error when postmaster.pid has invalid pid", func(t *testing.T) {
		tempDir := t.TempDir()
		pidFile := filepath.Join(tempDir, constants.PostmasterPidFile)
		if err := os.WriteFile(pidFile, []byte("abc\n"), 0644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}

		req := &idl.StartSegmentRequest{DataDir: tempDir, Wait: true, Timeout: 60, Options: "", EnvVars: map[string]string{}}
		_, err := agentServer.StartSegment(context.Background(), req)
		if err == nil {
			t.Fatal("expected error when pid is invalid")
		}
		if !strings.Contains(err.Error(), "failed parsing") || !strings.Contains(err.Error(), "postmaster.pid") {
			t.Errorf("expected error to contain 'failed parsing' and 'postmaster.pid', got %q", err.Error())
		}
	})

	t.Run("returns error when postmaster.pid exists but could not read it", func(t *testing.T) {
		tempDir := t.TempDir()
		pidFile := filepath.Join(tempDir, constants.PostmasterPidFile)
		if err := os.WriteFile(pidFile, []byte(""), 0644); err != nil {
			t.Fatalf("write pid file: %v", err)
		}
		origReadFile := utils.System.ReadFile
		utils.System.ReadFile = func(name string) ([]byte, error) { return nil, os.ErrPermission }
		defer func() { utils.System.ReadFile = origReadFile }()

		req := &idl.StartSegmentRequest{DataDir: tempDir, Wait: true, Timeout: 60, Options: "", EnvVars: map[string]string{}}
		_, err := agentServer.StartSegment(context.Background(), req)
		if err == nil {
			t.Fatal("expected error when ReadFile fails")
		}
		if !strings.Contains(err.Error(), "failed reading") || !strings.Contains(err.Error(), "postmaster.pid") {
			t.Errorf("expected error to contain 'failed reading' and 'postmaster.pid', got %q", err.Error())
		}
	})
}

func TestStopSegment(t *testing.T) {
	testhelper.SetupTestLogger()

	agentServer := agent.New(agent.Config{
		GpHome: "gpHome",
	})

	request := &idl.StopSegmentRequest{
		DataDir: "gpseg",
		Wait:    true,
		Timeout: 60,
		Options: "",
	}

	t.Run("successfully stops the segment", func(t *testing.T) {
		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true
			expectedUtility := "gpHome/bin/pg_ctl"
			if utility != expectedUtility {
				t.Fatalf("got %s, want %s", utility, expectedUtility)
			}

			expectedArgs := []string{"stop", "--pgdata", "gpseg", "--timeout", "60", "-w"}
			if !reflect.DeepEqual(args, expectedArgs) {
				t.Fatalf("got %+v, want %+v", args, expectedArgs)
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StopSegment(context.Background(), request)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})

	t.Run("returns appropriate error when it fails", func(t *testing.T) {
		utils.System.ExecCommandContext = exectest.NewCommandContext(exectest.Failure)
		defer utils.ResetSystemFunctions()

		expectedErrPrefix := "executing pg_ctl stop:"
		_, err := agentServer.StopSegment(context.Background(), request)
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %v", err, expectedErrPrefix)
		}
	})

	t.Run("passes stop mode option to pg_ctl command", func(t *testing.T) {
		requestWithOptions := &idl.StopSegmentRequest{
			DataDir: "gpseg",
			Wait:    true,
			Timeout: 60,
			Options: "-m fast",
		}

		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true
			expectedUtility := "gpHome/bin/pg_ctl"
			if utility != expectedUtility {
				t.Fatalf("got %s, want %s", utility, expectedUtility)
			}

			expectedArgs := []string{"stop", "--pgdata", "gpseg", "--timeout", "60", "-w", "-o", "-m fast"}
			if !reflect.DeepEqual(args, expectedArgs) {
				t.Fatalf("got %+v, want %+v", args, expectedArgs)
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StopSegment(context.Background(), requestWithOptions)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})

	t.Run("handles immediate stop mode", func(t *testing.T) {
		requestWithImmediateMode := &idl.StopSegmentRequest{
			DataDir: "gpseg",
			Wait:    true,
			Timeout: 60,
			Options: "-m immediate",
		}

		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true

			// Verify that "-o" and "-m immediate" are in the args
			foundOptions := false
			for i, arg := range args {
				if arg == "-o" && i+1 < len(args) && args[i+1] == "-m immediate" {
					foundOptions = true
					break
				}
			}

			if !foundOptions {
				t.Fatalf("expected '-o -m immediate' in args, got %+v", args)
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StopSegment(context.Background(), requestWithImmediateMode)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})

	t.Run("handles no-wait stop", func(t *testing.T) {
		requestNoWait := &idl.StopSegmentRequest{
			DataDir: "gpseg",
			Wait:    false,
			Timeout: 60,
			Options: "",
		}

		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true

			// Verify that "-w" is NOT in the args (no-wait stop uses neither -w nor -W)
			for _, arg := range args {
				if arg == "-w" {
					t.Fatalf("expected '-w' to not be in args for no-wait stop, got %+v", args)
				}
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StopSegment(context.Background(), requestNoWait)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})

	t.Run("respects custom timeout value", func(t *testing.T) {
		requestCustomTimeout := &idl.StopSegmentRequest{
			DataDir: "gpseg",
			Wait:    true,
			Timeout: 120,
			Options: "",
		}

		var pgCtlCalled bool
		utils.System.ExecCommandContext = exectest.NewCommandContextWithVerifier(exectest.Success, func(utility string, args ...string) {
			pgCtlCalled = true

			// Verify timeout value
			foundTimeout := false
			for i, arg := range args {
				if arg == "--timeout" && i+1 < len(args) && args[i+1] == "120" {
					foundTimeout = true
					break
				}
			}

			if !foundTimeout {
				t.Fatalf("expected '--timeout 120' in args, got %+v", args)
			}
		})
		defer utils.ResetSystemFunctions()

		_, err := agentServer.StopSegment(context.Background(), requestCustomTimeout)
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		if !pgCtlCalled {
			t.Fatalf("expected pg_ctl to be called")
		}
	})
}
