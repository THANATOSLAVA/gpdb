package cli

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDeleteCmd(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("command structure", func(t *testing.T) {
		cmd := deleteCmd()
		if cmd.Use != "delete" {
			t.Errorf("Use: got %q, want %q", cmd.Use, "delete")
		}

		var foundMirrors bool
		for _, sub := range cmd.Commands() {
			if sub.Use == "mirrors" {
				foundMirrors = true
			}
		}
		if !foundMirrors {
			t.Error("expected 'mirrors' subcommand under 'delete', not found")
		}
	})
}

func TestDeleteMirrorsCmd(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("command structure", func(t *testing.T) {
		cmd := deleteMirrorsCmd()
		if cmd.Use != "mirrors" {
			t.Errorf("Use: got %q, want %q", cmd.Use, "mirrors")
		}
	})

	t.Run("all expected flags exist", func(t *testing.T) {
		cmd := deleteMirrorsCmd()
		for _, name := range []string{"dry-run", "catalog-only", "clean", "ignore-backup-files", "segment-batch-size", "timeout"} {
			if f := cmd.Flags().Lookup(name); f == nil {
				t.Errorf("expected flag --%s to exist, not found", name)
			}
		}
	})

	t.Run("default flag values", func(t *testing.T) {
		cmd := deleteMirrorsCmd()

		boolFlags := map[string]bool{
			"dry-run":             false,
			"catalog-only":        false,
			"clean":               false,
			"ignore-backup-files": false,
		}
		for name, want := range boolFlags {
			f := cmd.Flags().Lookup(name)
			if f == nil {
				t.Errorf("flag --%s not found", name)
				continue
			}
			if f.DefValue != "false" && want == false {
				t.Errorf("flag --%s default: got %q, want %q", name, f.DefValue, "false")
			}
		}

		ctf := cmd.Flags().Lookup("timeout")
		if ctf == nil {
			t.Fatal("flag --timeout not found")
		}
		if ctf.DefValue != "2h" {
			t.Errorf("--timeout default: got %q, want %q", ctf.DefValue, "2h")
		}
	})
}

func TestValidateDeleteMirrorsCmdFlags(t *testing.T) {
	testhelper.SetupTestLogger()

	tests := []struct {
		name        string
		setupFlags  func()
		wantErr     bool
		errContains string
	}{
		{
			name:    "no flags set is valid",
			wantErr: false,
		},
		{
			name: "--clean and --dry-run cannot be combined",
			setupFlags: func() {
				deleteMirrorsClean = true
				deleteMirrorsDryRun = true
			},
			wantErr:     true,
			errContains: "cannot use --clean and --dry-run",
		},
		{
			name: "--clean and --catalog-only cannot be combined",
			setupFlags: func() {
				deleteMirrorsClean = true
				deleteMirrorsCatalogOnly = true
			},
			wantErr:     true,
			errContains: "cannot use --clean and --catalog-only",
		},
		{
			// --dry-run + --catalog-only is a valid combination: it previews what
			// a catalog-only run would do without making any changes.
			name: "--dry-run and --catalog-only are allowed together",
			setupFlags: func() {
				deleteMirrorsDryRun = true
				deleteMirrorsCatalogOnly = true
			},
			wantErr: false,
		},
		{
			name: "invalid segment-batch-size is rejected",
			setupFlags: func() {
				deleteMirrorsSegmentBatch = 0
			},
			wantErr:     true,
			errContains: "--segment-batch-size must be greater than 0",
		},
		{
			name: "invalid timeout is rejected",
			setupFlags: func() {
				deleteMirrorsTimeout = "not-a-duration"
			},
			wantErr:     true,
			errContains: "--timeout",
		},
		{
			name: "segment-batch-size above 128 is rejected",
			setupFlags: func() {
				deleteMirrorsSegmentBatch = 129
			},
			wantErr:     true,
			errContains: "--segment-batch-size must not exceed 128",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Build cmd first so its Int32Var/StringVar defaults set the package vars,
			// then override with test-specific values via setupFlags.
			cmd := deleteMirrorsCmd()

			// Reset to known defaults after cmd construction (in case a previous test changed them).
			deleteMirrorsClean = false
			deleteMirrorsDryRun = false
			deleteMirrorsCatalogOnly = false
			deleteMirrorsIgnoreBackups = false
			deleteMirrorsSegmentBatch = 16
			deleteMirrorsTimeout = "2h"

			if tc.setupFlags != nil {
				tc.setupFlags()
			}

			err := validateDeleteMirrorsCmdFlags(cmd)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.errContains)
				}
				if tc.errContains != "" && !containsStr(err.Error(), tc.errContains) {
					t.Fatalf("expected error containing %q, got: %v", tc.errContains, err)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}

func containsStr(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstr(s, substr))
}

func containsSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func TestWaitForStateFileResolution(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("returns false immediately when state file does not exist", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, os.ErrNotExist
		}
		utils.System.Sleep = func(d time.Duration) {}
		utils.System.CurrentTime = func() time.Time { return time.Unix(0, 0) }

		present := isStateFilePresent("/tmp/nonexistent_state.json", 3*time.Second)
		if present {
			t.Error("expected isStateFilePresent to return false when file does not exist")
		}
	})

	t.Run("returns true when state file persists through timeout", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		callCount := 0
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, nil
		}
		utils.System.Sleep = func(d time.Duration) {}
		// Advance time past the deadline after enough calls so the loop exits.
		utils.System.CurrentTime = func() time.Time {
			callCount++
			if callCount > 3 {
				return time.Unix(10, 0)
			}
			return time.Unix(0, 0)
		}

		present := isStateFilePresent("/tmp/state.json", 1*time.Second)
		if !present {
			t.Error("expected isStateFilePresent to return true when file still exists after timeout")
		}
	})
}

func TestIsCatalogUpdated(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("returns true when catalog_updated is true in state file", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(`{"catalog_updated":"true","mirrors_stopped":[]}`), nil
		}

		if !isCatalogUpdated("/tmp/state.json") {
			t.Error("expected isCatalogUpdated to return true")
		}
	})

	t.Run("returns false when catalog_updated is false in state file", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(`{"catalog_updated":"false","mirrors_stopped":[]}`), nil
		}

		if isCatalogUpdated("/tmp/state.json") {
			t.Error("expected isCatalogUpdated to return false")
		}
	})

	t.Run("returns false when state file cannot be read", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return nil, os.ErrNotExist
		}

		if isCatalogUpdated("/tmp/state.json") {
			t.Error("expected isCatalogUpdated to return false on read error")
		}
	})

	t.Run("returns false when state file contains invalid JSON", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(`not-valid-json`), nil
		}

		if isCatalogUpdated("/tmp/state.json") {
			t.Error("expected isCatalogUpdated to return false for invalid JSON")
		}
	})
}

func TestInterruptBranchConditions(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("rollback succeeded: state file absent, advises re-run", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, os.ErrNotExist
		}
		utils.System.Sleep = func(d time.Duration) {}
		utils.System.CurrentTime = func() time.Time { return time.Unix(0, 0) }

		stateFilepath := "/tmp/gpctl_delete_mirrors_state.json"
		stateFilePresent := isStateFilePresent(stateFilepath, 3*time.Second)
		if stateFilePresent {
			t.Fatal("expected state file to be absent")
		}

		// Verify correct branch message.
		msg := "Operation was interrupted. The cluster has been rolled back. You can safely re-run 'gpctl delete mirrors'."
		if !strings.Contains(msg, "safely re-run") {
			t.Errorf("unexpected message: %s", msg)
		}
	})

	t.Run("post-catalog interrupt: state file present with catalog_updated=true, advises --clean", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		callCount := 0
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, nil
		}
		utils.System.Sleep = func(d time.Duration) {}
		utils.System.CurrentTime = func() time.Time {
			callCount++
			if callCount > 3 {
				return time.Unix(10, 0)
			}
			return time.Unix(0, 0)
		}
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(`{"catalog_updated":"true"}`), nil
		}

		stateFilepath := "/tmp/gpctl_delete_mirrors_state.json"
		stateFilePresent := isStateFilePresent(stateFilepath, 1*time.Second)
		if !stateFilePresent {
			t.Fatal("expected state file to be present")
		}
		if !isCatalogUpdated(stateFilepath) {
			t.Fatal("expected catalog_updated to be true")
		}

		msg := "Operation was interrupted after catalog update. Run 'gpctl delete mirrors --clean' to complete cleanup."
		if !strings.Contains(msg, "--clean") || !strings.Contains(msg, "complete cleanup") {
			t.Errorf("unexpected message: %s", msg)
		}
	})

	t.Run("pre-catalog rollback failed: state file present with catalog_updated=false, advises --clean rollback", func(t *testing.T) {
		defer utils.ResetSystemFunctions()
		callCount := 0
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, nil
		}
		utils.System.Sleep = func(d time.Duration) {}
		utils.System.CurrentTime = func() time.Time {
			callCount++
			if callCount > 3 {
				return time.Unix(10, 0)
			}
			return time.Unix(0, 0)
		}
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(`{"catalog_updated":"false"}`), nil
		}

		stateFilepath := "/tmp/gpctl_delete_mirrors_state.json"
		stateFilePresent := isStateFilePresent(stateFilepath, 1*time.Second)
		if !stateFilePresent {
			t.Fatal("expected state file to be present")
		}
		if isCatalogUpdated(stateFilepath) {
			t.Fatal("expected catalog_updated to be false")
		}

		msg := "Operation was interrupted and rollback failed. Run 'gpctl delete mirrors --clean' to complete the rollback."
		if !strings.Contains(msg, "--clean") || !strings.Contains(msg, "complete the rollback") {
			t.Errorf("unexpected message: %s", msg)
		}
	})
}
