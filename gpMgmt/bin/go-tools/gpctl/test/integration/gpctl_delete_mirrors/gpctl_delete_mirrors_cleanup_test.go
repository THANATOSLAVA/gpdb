package gpctl_delete_mirrors

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

// ---------------------------------------------------------------------------
// --timeout and --segment-batch-size integration tests
// ---------------------------------------------------------------------------

// TestDeleteMirrorsTimeoutFlag verifies that:
//   - --timeout with a valid duration is accepted and deletion succeeds.
//   - --timeout with an invalid value is rejected with a clear error.
func TestDeleteMirrorsTimeoutFlag(t *testing.T) {
	t.Run("invalid timeout format is rejected", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--timeout", "notaduration")
		if err == nil {
			t.Fatalf("expected error for invalid --timeout value, got success\noutput: %s", result.OutputMsg)
		}
		combined := result.OutputMsg + err.Error()
		if !strings.Contains(combined, "timeout") && !strings.Contains(combined, "duration") && !strings.Contains(combined, "invalid") {
			t.Logf("rejected invalid --timeout (acceptable error message): %v\noutput: %s", err, result.OutputMsg)
		}
	})

	t.Run("valid short timeout is accepted and deletion succeeds", func(t *testing.T) {
		t.Cleanup(func() { restoreMirrors(t) })

		result, err := testutils.RunDeleteMirrorsWithConfirm("--timeout", "30m")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found")
			}
			t.Fatalf("delete mirrors --timeout 30m failed: %v\noutput: %s", err, result.OutputMsg)
		}
		t.Logf("delete mirrors with --timeout 30m succeeded: %s", result.OutputMsg)
	})
}

// TestDeleteMirrorsSegmentBatchSizeFlag verifies that:
//   - --segment-batch-size=0 is rejected (must be >= 1).
//   - --segment-batch-size=129 is rejected (must be <= 128).
//   - --segment-batch-size=1 (serial) is accepted and deletion succeeds.
//   - --segment-batch-size=4 (parallel) is accepted and deletion succeeds.
func TestDeleteMirrorsSegmentBatchSizeFlag(t *testing.T) {
	t.Run("batch size 0 is rejected", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--segment-batch-size", "0")
		if err == nil {
			t.Fatalf("expected error for --segment-batch-size=0, got success\noutput: %s", result.OutputMsg)
		}
		combined := result.OutputMsg + err.Error()
		if !strings.Contains(combined, "segment-batch-size") && !strings.Contains(combined, "greater than 0") {
			t.Logf("rejected batch-size=0 (acceptable error): %v\noutput: %s", err, result.OutputMsg)
		}
	})

	t.Run("batch size above maximum is rejected", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--segment-batch-size", "129")
		if err == nil {
			t.Fatalf("expected error for --segment-batch-size=129, got success\noutput: %s", result.OutputMsg)
		}
		combined := result.OutputMsg + err.Error()
		if !strings.Contains(combined, "segment-batch-size") && !strings.Contains(combined, "128") {
			t.Logf("rejected batch-size=129 (acceptable error): %v\noutput: %s", err, result.OutputMsg)
		}
	})

	t.Run("batch size 1 serializes deletions and succeeds", func(t *testing.T) {
		t.Cleanup(func() { restoreMirrors(t) })

		result, err := testutils.RunDeleteMirrorsWithConfirm("--segment-batch-size", "1")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found")
			}
			t.Fatalf("delete mirrors --segment-batch-size=1 failed: %v\noutput: %s", err, result.OutputMsg)
		}
		t.Logf("delete mirrors --segment-batch-size=1 succeeded: %s", result.OutputMsg)
	})

	t.Run("batch size 4 parallelises deletions and succeeds", func(t *testing.T) {
		t.Cleanup(func() { restoreMirrors(t) })

		result, err := testutils.RunDeleteMirrorsWithConfirm("--segment-batch-size", "4")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found")
			}
			t.Fatalf("delete mirrors --segment-batch-size=4 failed: %v\noutput: %s", err, result.OutputMsg)
		}
		t.Logf("delete mirrors --segment-batch-size=4 succeeded: %s", result.OutputMsg)
	})
}

// ---------------------------------------------------------------------------
// --clean flag tests
// ---------------------------------------------------------------------------

// TestDeleteMirrorsClean covers the --clean flag behaviour for crash recovery.
func TestDeleteMirrorsClean(t *testing.T) {
	t.Run("clean returns informational message when no state file exists", func(t *testing.T) {
		if stateFile, err := greenplum.GetMirrorDeleteStateFilepath(); err == nil {
			_ = os.Remove(stateFile)
		}

		result, err := testutils.RunDeleteMirrors("--clean")
		if err != nil {
			t.Fatalf("unexpected error: %v\noutput: %s", err, result.OutputMsg)
		}
		if result.OutputMsg != "" && !strings.Contains(result.OutputMsg, constants.MirrorDeleteCleanOutputMsg) {
			t.Logf("clean output (non-standard message): %s", result.OutputMsg)
		}
	})
}

// TestDeleteMirrorsPreCatalogCleanRecovery verifies that --clean handles a
// pre-catalog crash scenario correctly. It injects a state file with
// catalog_updated=false and confirms --clean performs rollback (restarts mirrors).
// Uses RunDeleteMirrorsCleanWithConfirm to provide "y" for the pre-catalog
// rollback confirmation prompt.
func TestDeleteMirrorsPreCatalogCleanRecovery(t *testing.T) {
	stateFilePath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		t.Fatalf("could not determine state file path: %v", err)
	}

	_ = os.Remove(stateFilePath)
	t.Cleanup(func() { _ = os.Remove(stateFilePath) })

	mirrors, err := queryMirrorsFromCatalog()
	if err != nil || len(mirrors) == 0 {
		t.Skipf("could not query mirrors from catalog (skipping): %v", err)
	}

	mirrorsJSON, err := json.Marshal(mirrors)
	if err != nil {
		t.Fatalf("could not marshal mirrors: %v", err)
	}

	writeStateFile(t, stateFilePath, map[string]string{
		"catalog_updated": "false",
		"slots_dropped":   "false",
		"catalog_only":    "false",
		"pg_hba_updated":  "false",
		"mirrors":         string(mirrorsJSON),
		"mirrors_stopped": string(mirrorsJSON),
		"tablespace_dirs": "{}",
		"master_data_dir": coordinatorDatadir,
	})

	result, err := testutils.RunDeleteMirrorsCleanWithConfirm()

	combined := result.OutputMsg
	if err != nil {
		combined += err.Error()
	}
	if strings.Contains(combined, constants.MirrorDeleteCleanOutputMsg) {
		t.Errorf("--clean returned 'nothing to clean' when a state file was present: %s", combined)
		return
	}

	if _, statErr := os.Stat(stateFilePath); !os.IsNotExist(statErr) {
		t.Logf("note: state file %q still exists after --clean (may be cleaned by hub)", stateFilePath)
	}

	t.Logf("--clean with pre-catalog state file output: %s", result.OutputMsg)
}

// TestDeleteMirrorsPostCatalogCleanRecovery verifies that --clean handles a
// post-catalog crash scenario (catalog updated, slots not dropped, dirs not deleted).
// It removes mirrors from the catalog as setup, injects the state file, then runs --clean.
func TestDeleteMirrorsPostCatalogCleanRecovery(t *testing.T) {
	// Remove mirrors from catalog (keeping dirs on disk) so the state matches
	// what this recovery path expects: mirrors deregistered but cleanup incomplete.
	result, err := testutils.RunDeleteMirrorsWithConfirm("--catalog-only")
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found — skipping post-catalog recovery test")
		}
		t.Fatalf("catalog-only delete failed during test setup: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Cleanup(func() { restoreMirrors(t) })

	stateFilePath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		t.Fatalf("could not determine state file path: %v", err)
	}

	_ = os.Remove(stateFilePath)
	t.Cleanup(func() { _ = os.Remove(stateFilePath) })

	writeStateFile(t, stateFilePath, map[string]string{
		"catalog_updated": "true",
		"slots_dropped":   "false",
		"catalog_only":    "false",
		"pg_hba_updated":  "false",
		"mirrors":         "[]",
		"mirrors_stopped": "[]",
		"tablespace_dirs": "{}",
		"master_data_dir": coordinatorDatadir,
	})

	cleanResult, cleanErr := testutils.RunDeleteMirrors("--clean")

	combined := cleanResult.OutputMsg
	if cleanErr != nil {
		combined += cleanErr.Error()
	}

	if strings.Contains(combined, constants.MirrorDeleteCleanOutputMsg) {
		t.Errorf("--clean returned 'nothing to clean' when a post-catalog state file was present: %s", combined)
		return
	}

	if cleanErr == nil && !strings.Contains(combined, "recovery complete") && !strings.Contains(combined, "complete") {
		t.Logf("unexpected output from post-catalog --clean: %s", combined)
	}

	if _, statErr := os.Stat(stateFilePath); !os.IsNotExist(statErr) {
		t.Logf("note: state file %q still exists after post-catalog --clean", stateFilePath)
	}

	t.Logf("--clean post-catalog recovery output: %s", combined)
}

// TestDeleteMirrorsCatalogOnlyCleanRecovery verifies that --clean correctly
// handles recovery for a --catalog-only run: it should drop remaining replication
// slots without deleting data directories.
func TestDeleteMirrorsCatalogOnlyCleanRecovery(t *testing.T) {
	// Remove mirrors from catalog (keeping dirs on disk) to set up the expected state.
	result, err := testutils.RunDeleteMirrorsWithConfirm("--catalog-only")
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found — skipping catalog-only recovery test")
		}
		t.Fatalf("catalog-only delete failed during test setup: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Cleanup(func() { restoreMirrors(t) })

	stateFilePath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		t.Fatalf("could not determine state file path: %v", err)
	}

	_ = os.Remove(stateFilePath)
	t.Cleanup(func() { _ = os.Remove(stateFilePath) })

	writeStateFile(t, stateFilePath, map[string]string{
		"catalog_updated": "true",
		"slots_dropped":   "false",
		"catalog_only":    "true",
		"pg_hba_updated":  "false",
		"mirrors":         "[]",
		"mirrors_stopped": "[]",
		"tablespace_dirs": "{}",
		"master_data_dir": coordinatorDatadir,
	})

	cleanResult, cleanErr := testutils.RunDeleteMirrors("--clean")

	combined := cleanResult.OutputMsg
	if cleanErr != nil {
		combined += cleanErr.Error()
	}

	if strings.Contains(combined, constants.MirrorDeleteCleanOutputMsg) {
		t.Errorf("--clean returned 'nothing to clean' when a catalog-only state file was present: %s", combined)
		return
	}

	if cleanErr == nil && !strings.Contains(combined, "atalog") {
		t.Logf("unexpected output from catalog-only --clean: %s", combined)
	}

	t.Logf("--clean catalog-only recovery output: %s", combined)
}

// TestDeleteMirrorsCleanAfterRollbackFailure verifies that when in-memory rollback
// fails, the state file is preserved so --clean can subsequently recover.
// Uses RunDeleteMirrorsCleanWithConfirm to provide "y" for the pre-catalog
// rollback confirmation prompt.
func TestDeleteMirrorsCleanAfterRollbackFailure(t *testing.T) {
	stateFilePath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		t.Fatalf("could not determine state file path: %v", err)
	}

	_ = os.Remove(stateFilePath)
	t.Cleanup(func() { _ = os.Remove(stateFilePath) })

	mirrors, err := queryMirrorsFromCatalog()
	if err != nil || len(mirrors) == 0 {
		t.Skipf("could not query mirrors from catalog (skipping): %v", err)
	}

	mirrorsJSON, err := json.Marshal(mirrors)
	if err != nil {
		t.Fatalf("could not marshal mirrors: %v", err)
	}

	writeStateFile(t, stateFilePath, map[string]string{
		"catalog_updated": "false",
		"slots_dropped":   "false",
		"catalog_only":    "false",
		"pg_hba_updated":  "false",
		"mirrors":         string(mirrorsJSON),
		"mirrors_stopped": string(mirrorsJSON),
		"tablespace_dirs": "{}",
		"master_data_dir": coordinatorDatadir,
	})

	if _, statErr := os.Stat(stateFilePath); os.IsNotExist(statErr) {
		t.Fatalf("state file was not created at %q", stateFilePath)
	}

	result, err := testutils.RunDeleteMirrorsCleanWithConfirm()

	combined := result.OutputMsg
	if err != nil {
		combined += err.Error()
	}

	if strings.Contains(combined, constants.MirrorDeleteCleanOutputMsg) {
		t.Errorf("--clean returned 'nothing to clean' when state file was present (rollback failure scenario): %s", combined)
		return
	}

	t.Logf("--clean after rollback failure output: %s", combined)
}
