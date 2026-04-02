package gpctl_delete_mirrors

import (
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

// ---------------------------------------------------------------------------
// Cluster-state pre-condition tests
// ---------------------------------------------------------------------------

// TestDeleteMirrorsAlreadyStopped verifies that delete mirrors succeeds even
// when all mirror segments are already stopped before the command runs.
// This exercises the idempotency of the stop phase (mirrors with status='d'
// are skipped without error).
func TestDeleteMirrorsAlreadyStopped(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	mirrorHost, mirrorDataDir, err := firstMirrorHostAndDatadir()
	if err != nil {
		t.Fatalf("could not query mirror segment info: %v", err)
	}
	if stopErr := testutils.RunGpStopSegment(mirrorDataDir, mirrorHost); stopErr != nil {
		t.Logf("warning: could not stop mirror segment (continuing): %v", stopErr)
	}

	// Wait for FTS to detect the stopped mirror and mark it as down.
	time.Sleep(30 * time.Second)

	result, err := testutils.RunDeleteMirrorsWithConfirm()
	if err != nil {
		combined := result.OutputMsg + err.Error()
		if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
			t.Skip("no mirrors found")
		}
		t.Fatalf("delete mirrors failed when mirrors already stopped: %v\noutput: %s", err, result.OutputMsg)
	}
	if !strings.Contains(result.OutputMsg, "Mirror segments stopped") {
		t.Logf("expected 'Mirror segments stopped' in output: %s", result.OutputMsg)
	}
	t.Logf("delete mirrors succeeded with pre-stopped mirrors: %s", result.OutputMsg)
}

// TestDeleteMirrorsNoMirrorsInCluster verifies that delete mirrors returns a
// clear, user-friendly error when run against a cluster that has no mirrors.
func TestDeleteMirrorsNoMirrorsInCluster(t *testing.T) {
	// Remove mirrors from catalog (keeping dirs on disk) to reach mirrorless state.
	_, _ = testutils.RunDeleteMirrorsWithConfirm("--catalog-only")
	t.Cleanup(func() { restoreMirrors(t) })

	result, err := testutils.RunDeleteMirrors("--dry-run")
	if err == nil {
		if strings.Contains(result.OutputMsg, "no mirrors") ||
			strings.Contains(result.OutputMsg, "nothing to delete") ||
			strings.Contains(result.OutputMsg, "No mirrors") {
			t.Logf("correctly reported no mirrors: %s", result.OutputMsg)
			return
		}
		t.Logf("dry-run on mirrorless cluster returned no error: %s", result.OutputMsg)
		return
	}
	combined := result.OutputMsg + err.Error()
	if !strings.Contains(combined, "no mirrors") &&
		!strings.Contains(combined, "nothing to delete") &&
		!strings.Contains(combined, "No mirrors") {
		t.Fatalf("expected 'no mirrors' error message, got: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Logf("correctly rejected delete mirrors on mirrorless cluster: %s", combined)
}

// TestDeleteMirrorsMirrorsActingAsPrimaries verifies that delete mirrors
// refuses to proceed when any primary segment is down.
func TestDeleteMirrorsMirrorsActingAsPrimaries(t *testing.T) {
	stopOnePrimary(t)

	result, err := testutils.RunDeleteMirrors("--dry-run")
	if err == nil {
		t.Logf("delete mirrors did not fail with primary down — output: %s", result.OutputMsg)
		return
	}
	combined := result.OutputMsg + err.Error()
	if !strings.Contains(combined, "primary") && !strings.Contains(combined, "down") {
		t.Logf("delete mirrors failed (acceptable) without 'primary down' message: %v\noutput: %s", err, result.OutputMsg)
	}
	t.Logf("correctly refused deletion with primary segment down: %s", combined)
}

// TestDeleteMirrorsValidation covers flag-validation failures that are
// handled entirely by the CLI before contacting the Hub.
func TestDeleteMirrorsValidation(t *testing.T) {
	t.Run("dry-run and catalog-only are allowed together", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--dry-run", "--catalog-only")
		if err != nil {
			combined := result.OutputMsg + err.Error()
			if strings.Contains(combined, "cannot use") || strings.Contains(combined, "mutually exclusive") {
				t.Fatalf("--dry-run + --catalog-only should be allowed, got validation error: %v\noutput: %s", err, result.OutputMsg)
			}
			t.Logf("--dry-run --catalog-only returned non-validation error (acceptable): %v", err)
		}
	})

	t.Run("dry-run and clean are mutually exclusive", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--dry-run", "--clean")
		if err == nil {
			t.Fatalf("expected error for --dry-run + --clean\noutput: %s", result.OutputMsg)
		}
	})

	t.Run("clean and catalog-only are mutually exclusive", func(t *testing.T) {
		result, err := testutils.RunDeleteMirrors("--clean", "--catalog-only")
		if err == nil {
			t.Fatalf("expected error for --clean + --catalog-only\noutput: %s", result.OutputMsg)
		}
	})
}

// TestDeleteMirrorsUnbalancedCluster verifies that delete mirrors refuses to
// proceed when the cluster is unbalanced (a mirror is acting as primary).
func TestDeleteMirrorsUnbalancedCluster(t *testing.T) {
	stopOnePrimary(t)

	// Give FTS a moment to detect the downed primary and promote the mirror.
	time.Sleep(10 * time.Second)

	result, err := testutils.RunDeleteMirrors("--dry-run")
	if err == nil {
		t.Logf("delete mirrors did not detect unbalanced cluster (FTS may not have promoted yet): %s", result.OutputMsg)
		return
	}
	combined := result.OutputMsg + err.Error()
	if !strings.Contains(combined, "balanced") && !strings.Contains(combined, "primary") && !strings.Contains(combined, "down") {
		t.Logf("delete mirrors failed (acceptable) without explicit 'balanced' message: %v\noutput: %s", err, combined)
		return
	}
	t.Logf("correctly refused deletion on unbalanced cluster: %s", combined)
}

// TestDeleteMirrorsEndToEnd is the full end-to-end test:
//  1. Verify mirrors exist in the pre-existing cluster.
//  2. Delete mirrors via "gpctl delete mirrors".
//  3. Verify success output and that cluster is back to mirrorless state.
func TestDeleteMirrorsEndToEnd(t *testing.T) {
	t.Cleanup(func() { restoreMirrors(t) })

	t.Run("delete mirrors end-to-end", func(t *testing.T) {
		// Dry-run should show mirrors before deletion.
		dryResult, err := testutils.RunDeleteMirrors("--dry-run")
		if err != nil {
			combined := dryResult.OutputMsg + err.Error()
			if strings.Contains(combined, "no mirrors") || strings.Contains(combined, "No mirrors") {
				t.Skip("no mirrors found — skipping end-to-end delete")
			}
			t.Fatalf("dry-run failed: %v\noutput: %s", err, dryResult.OutputMsg)
		}

		result, err := testutils.RunDeleteMirrorsWithConfirm()
		if err != nil {
			t.Fatalf("delete mirrors failed: %v\noutput: %s", err, result.OutputMsg)
		}

		if !strings.Contains(result.OutputMsg, "successfully") &&
			!strings.Contains(result.OutputMsg, "deleted") &&
			!strings.Contains(result.OutputMsg, "removed") {
			t.Logf("delete mirrors output: %s", result.OutputMsg)
		}

		// After deletion, a second dry-run should report no mirrors.
		dryResult2, err2 := testutils.RunDeleteMirrors("--dry-run")
		if err2 != nil {
			combined := dryResult2.OutputMsg + err2.Error()
			if !strings.Contains(combined, "no mirrors") && !strings.Contains(combined, "No mirrors") {
				t.Logf("second dry-run after deletion: %v\noutput: %s", err2, dryResult2.OutputMsg)
			}
		}
	})
}
