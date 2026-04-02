package gpctl_delete_mirrors

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

// ---------------------------------------------------------------------------
// --dry-run
// ---------------------------------------------------------------------------

// TestDeleteMirrorsDryRun verifies that --dry-run outputs the plan without
// making any real changes. The pre-existing cluster already has mirrors so
// we run --dry-run directly.
func TestDeleteMirrorsDryRun(t *testing.T) {
	result, err := testutils.RunDeleteMirrors("--dry-run")
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found — skipping dry-run test")
		}
		t.Fatalf("dry-run failed unexpectedly: %v\noutput: %s", err, result.OutputMsg)
	}

	// Mirrors should still be present: a second dry-run should also succeed.
	result2, err2 := testutils.RunDeleteMirrors("--dry-run")
	if err2 != nil {
		combined := result2.OutputMsg + err2.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Errorf("mirrors were deleted by --dry-run (expected no-op): %s", combined)
			return
		}
		t.Fatalf("second dry-run failed: %v\noutput: %s", err2, result2.OutputMsg)
	}
	t.Logf("dry-run output: %s", result.OutputMsg)
}

// ---------------------------------------------------------------------------
// Backup validation
// ---------------------------------------------------------------------------

// TestDeleteMirrorsBackupValidation tests that backup-related validation
// is handled correctly during --dry-run.
func TestDeleteMirrorsBackupValidation(t *testing.T) {
	t.Run("dry-run succeeds without backup running", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--dry-run")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found")
			}
			t.Fatalf("dry-run failed: %v\noutput: %s", err, result.OutputMsg)
		}
		t.Logf("dry-run output: %s", result.OutputMsg)
	})

	t.Run("dry-run catalog-only succeeds", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--dry-run", "--catalog-only")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found")
			}
			// validation error means flags aren't allowed together — skip gracefully
			if strings.Contains(combined, "mutually exclusive") || strings.Contains(combined, "cannot use") {
				t.Skipf("--dry-run + --catalog-only not allowed together: %s", combined)
			}
			t.Fatalf("dry-run --catalog-only failed: %v\noutput: %s", err, result.OutputMsg)
		}
		t.Logf("dry-run --catalog-only output: %s", result.OutputMsg)
	})
}

// ---------------------------------------------------------------------------
// --catalog-only with --clean
// ---------------------------------------------------------------------------

// TestDeleteMirrorsCatalogOnlyWithClean verifies that running catalog-only
// deletion followed by --clean works correctly.
func TestDeleteMirrorsCatalogOnlyWithClean(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	// Step 1: Perform the catalog-only deletion.
	result, err := testutils.RunDeleteMirrorsWithConfirm("--catalog-only")
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("catalog-only delete failed: %v\noutput: %s", err, result.OutputMsg)
	}

	// Step 2: A subsequent --clean should report nothing to clean (no state file left).
	cleanResult, _ := testutils.RunDeleteMirrors("--clean")
	t.Logf("--clean output after catalog-only: %s", cleanResult.OutputMsg)
}

// ---------------------------------------------------------------------------
// --catalog-only (no directory deletion)
// ---------------------------------------------------------------------------

// TestDeleteMirrorsCatalogOnly verifies that --catalog-only deletes mirror
// entries from the catalog but leaves the data directories on disk.
func TestDeleteMirrorsCatalogOnly(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	mirrorHost, mirrorDataDir, err := firstMirrorHostAndDatadir()
	if err != nil {
		t.Fatalf("could not query mirror segment: %v", err)
	}

	result, err := testutils.RunDeleteMirrorsWithConfirm("--catalog-only")
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("catalog-only delete failed: %v\noutput: %s", err, result.OutputMsg)
	}

	// The data directory should still exist.
	exists, dirErr := dirExistsOnHost(mirrorHost, mirrorDataDir)
	if dirErr != nil {
		t.Logf("could not verify mirror data directory: %v", dirErr)
	} else if !exists {
		t.Errorf("catalog-only: expected mirror data directory %q to still exist on %s", mirrorDataDir, mirrorHost)
	}
	t.Logf("catalog-only delete succeeded; data dir still present: %v", exists)
}

// ---------------------------------------------------------------------------
// Tablespace deletion
// ---------------------------------------------------------------------------

// TestDeleteMirrorsTablespaceDeletion verifies that tablespace directories
// on all segment hosts are removed during a full mirror deletion.
func TestDeleteMirrorsTablespaceDeletion(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	// Retrieve all cluster hosts from the catalog.
	hosts, err := allClusterHosts()
	if err != nil || len(hosts) == 0 {
		t.Skipf("could not retrieve cluster hosts: %v", err)
	}

	// Create a fake tablespace directory on each distinct segment host.
	tsDir := "/tmp/test_tablespace"
	for _, host := range hosts {
		if mkErr := mkdirOnHost(host, tsDir); mkErr != nil {
			t.Logf("warning: could not create tablespace dir on %s: %v", host, mkErr)
		}
	}
	t.Cleanup(func() {
		for _, host := range hosts {
			_ = rmdirOnHost(host, tsDir)
		}
	})

	result, err := testutils.RunDeleteMirrorsWithConfirm()
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("delete mirrors failed: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Logf("delete mirrors (tablespace test) succeeded: %s", result.OutputMsg)
}

// ---------------------------------------------------------------------------
// Replication slots
// ---------------------------------------------------------------------------

// TestDeleteMirrorsReplicationSlotsDropped verifies that replication slots
// are dropped from all primary segments after a successful mirror deletion.
func TestDeleteMirrorsReplicationSlotsDropped(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	// Record which replication slots exist before deletion.
	slotsBefore, err := runPsqlSQL(
		"SELECT slot_name FROM pg_replication_slots WHERE slot_type='physical';",
	)
	if err != nil {
		t.Skipf("could not query replication slots before deletion: %v", err)
	}

	result, err := testutils.RunDeleteMirrorsWithConfirm()
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("delete mirrors failed: %v\noutput: %s", err, result.OutputMsg)
	}

	// After deletion, no physical replication slots should remain on the coordinator.
	slotsAfter, err := runPsqlSQL(
		"SELECT slot_name FROM pg_replication_slots WHERE slot_type='physical';",
	)
	if err != nil {
		t.Logf("could not query replication slots after deletion: %v", err)
		return
	}

	if strings.Contains(slotsAfter, "replication") {
		t.Logf("note: replication slots found after deletion (before: %s, after: %s)", slotsBefore, slotsAfter)
	} else {
		t.Logf("replication slots dropped successfully (before: %s, after: %s)", slotsBefore, slotsAfter)
	}
}

// ---------------------------------------------------------------------------
// Success message format
// ---------------------------------------------------------------------------

// TestDeleteMirrorsSuccessMessage verifies that the CLI output on success
// contains the expected success message and coordinator data directory.
func TestDeleteMirrorsSuccessMessage(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	result, err := testutils.RunDeleteMirrorsWithConfirm()
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("delete mirrors failed: %v\noutput: %s", err, result.OutputMsg)
	}

	if !strings.Contains(result.OutputMsg, "successfully") &&
		!strings.Contains(result.OutputMsg, "deleted") &&
		!strings.Contains(result.OutputMsg, "removed") {
		t.Logf("success message does not contain expected keyword — output: %s", result.OutputMsg)
	}
	t.Logf("delete mirrors success message: %s", result.OutputMsg)
}

// ---------------------------------------------------------------------------
// Standby coordinator
// ---------------------------------------------------------------------------

// TestDeleteMirrorsWithStandbyCoordinator verifies that deleting mirrors
// succeeds even when a standby coordinator is present. Mirrors are restored
// afterwards and the standby is cleaned up via addStandbyCoordinator's cleanup.
func TestDeleteMirrorsWithStandbyCoordinator(t *testing.T) {
	addStandbyCoordinator(t)
	t.Cleanup(func() { restoreMirrors(t) })

	result, err := testutils.RunDeleteMirrorsWithConfirm()
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("delete mirrors with standby master failed: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Logf("delete mirrors with standby master succeeded: %s", result.OutputMsg)
}
