package hub

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"google.golang.org/grpc/codes"
	grpcStatus "google.golang.org/grpc/status"
)

// groupMirrorSegmentInfoByHost converts a greenplum.Segment slice into per-host
// MirrorSegmentInfo slices (used for agent RPC requests).
func groupMirrorSegmentInfoByHost(mirrors []greenplum.Segment) map[string][]*idl.MirrorSegmentInfo {
	m := make(map[string][]*idl.MirrorSegmentInfo)
	for _, mirror := range mirrors {
		m[mirror.Hostname] = append(m[mirror.Hostname], &idl.MirrorSegmentInfo{
			Dbid:          int32(mirror.Dbid),
			ContentId:     int32(mirror.Content),
			DataDirectory: mirror.DataDir,
		})
	}
	return m
}

// deleteMirrorsOpMu serializes concurrent DeleteMirrors RPC invocations at the
// Hub level. Per the architecture requirements, mutually exclusive operations
// must be rejected at the Hub, not the CLI, because multiple CLI sessions can
// target the same Hub simultaneously.
var deleteMirrorsOpMu sync.Mutex

// deleteMirrorsStateKeys are the keys written to the state file during a DeleteMirrors run.
const (
	stateKeyMirrors        = "mirrors"
	stateKeyTablespaceDirs = "tablespace_dirs"
	stateKeyCatalogUpdated = "catalog_updated"
	stateKeySlotsDropped   = "slots_dropped"
	// stateKeyCatalogOnly records whether the original run used --catalog-only.
	// CleanDeleteMirrors reads this flag to skip directory deletion (honoring the
	// user's intent: directories were deliberately left on disk).
	stateKeyCatalogOnly = "catalog_only"
	// stateKeyMirrorsStopped records the subset of mirrors that were actually stopped
	// by this operation (status='u' at start). --clean uses this to restart only those
	// mirrors, avoiding attempts to start segments that were already down before the run.
	stateKeyMirrorsStopped = "mirrors_stopped"
	// stateKeyPgHbaUpdated records whether updatePgHbaForMirrors(remove=true) completed.
	// If the hub crashes between pg_hba removal and catalog commit, --clean uses this
	// flag to conditionally restore pg_hba entries on primaries before restarting mirrors.
	stateKeyPgHbaUpdated = "pg_hba_updated"
	// stateKeyMasterDataDir records the master data directory path used during the original run.
	// --clean reads this key so the hub does not rely on MASTER_DATA_DIRECTORY being set in
	// the hub process environment, which is not guaranteed when the RPC is called remotely or via API.
	stateKeyMasterDataDir = "master_data_dir"
)

// DeleteMirrors is the Hub RPC handler for `gpctl delete mirrors`.
// It orchestrates mirror removal in the following order:
//
//  1. Validate: no primary segments are down.
//  2. Validate: no backup files in mirror directories (fails early if detected).
//  3. Cache tablespace directory paths per mirror (pre-catalog, while catalog intact).
//  4. Stop mirror segments via Agent StopSegment RPC (skips already-down mirrors).
//  5. Trigger FTS probe (non-utility conn internally) then poll catalog until
//     all mirrors are status='d' — fatal if not achieved within GUC-derived timeout.
//  6. Remove mirror replication entries from pg_hba.conf on all primaries.
//  7. Deregister mirrors from catalog (atomic transaction, no-return point).
//  8. Drop mirror replication slots on primaries (non-fatal if already absent).
//  9. Delete mirror data and tablespace directories unless --catalog-only (non-fatal per host).
//
// 10. Clean up the state file.
func (s *Server) DeleteMirrors(req *idl.DeleteMirrorsRequest, stream idl.Hub_DeleteMirrorsServer) error {
	if req == nil {
		return fmt.Errorf("DeleteMirrors: request must not be nil")
	}

	// Enforce mutual exclusion: reject concurrent DeleteMirrors invocations.
	if !deleteMirrorsOpMu.TryLock() {
		return grpcStatus.Error(codes.FailedPrecondition,
			"another 'gpctl delete mirrors' operation is already running on this Hub; wait for it to complete")
	}
	defer deleteMirrorsOpMu.Unlock()

	if req.GetOptions().GetVerbose() {
		gplog.Debug("DeleteMirrors: verbose mode enabled")
	}

	hubStream := NewHubStream(stream)

	segmentBatchSize := req.SegmentBatchSize
	if segmentBatchSize <= 0 {
		segmentBatchSize = constants.DefaultDeleteMirrorsSegmentBatchSize
		hubStream.StreamLogMsg(fmt.Sprintf("Using default segment batch size: %d", segmentBatchSize), idl.LogLevel_DEBUG)
	}

	dirTimeout := req.DirectoryTimeoutSeconds
	if dirTimeout <= 0 {
		dirTimeout = constants.DefaultDeleteMirrorsDirectoryTimeoutSeconds
		hubStream.StreamLogMsg(fmt.Sprintf("Using default directory deletion timeout: %d seconds", dirTimeout), idl.LogLevel_DEBUG)
	}

	// Stream effective parameter values before any cluster operations so operators
	// can confirm configured settings. Suppress for dry-run where these values are
	// irrelevant (directory deletion does not run in dry-run mode).
	if !req.GetOptions().GetDryRun() {
		hubStream.StreamLogMsg(fmt.Sprintf("Segment batch size: %d, directory deletion timeout: %ds", segmentBatchSize, dirTimeout))
	}

	coordinatorDataDir := strings.TrimSpace(req.CoordinatorDataDir)
	if coordinatorDataDir == "" {
		return utils.LogAndReturnError(fmt.Errorf("master data directory must be provided in the request"))
	}

	// localCtx is derived from context.Background() and is cancelled only by
	// defer localCancel() when DeleteMirrors returns normally. It is intentionally
	// NOT cancelled on Ctrl+C (stream.Context() cancellation).
	//
	// This is the key to reliable rollback: HandleRPCContextCancellation selects on
	// both localCtx.Done() and rpcCtx (stream.Context()) Done(). If we also cancelled
	// localCtx on Ctrl+C (via a bridge goroutine), both channels would fire at the
	// same time and the Go runtime could pick localCtx.Done(), returning without
	// calling the rollback cleanup function. By keeping localCtx independent, only
	// rpcCtx.Done() fires on Ctrl+C, so the rollback is always invoked.
	//
	// In-progress agent RPCs and poll loops use stream.Context() directly (not
	// localCtx), so they are still cancelled immediately when the user presses Ctrl+C.
	localCtx, localCancel := context.WithCancel(context.Background())
	defer localCancel()

	status := &idl.DeleteMirrorsStatus{}

	// -- Connect and load cluster state -------------------------------------------

	hubStream.StreamLogMsg("Connecting to cluster")

	conn, connErr := greenplum.GetCoordinatorConn(stream.Context(), coordinatorDataDir, constants.DefaultDatabase, true)
	if connErr != nil {
		return utils.LogAndReturnError(fmt.Errorf("connecting to coordinator: %w", connErr))
	}
	defer func() {
		if conn != nil && conn.DB != nil {
			conn.DB.Close()
		}
	}()

	gparray, gpArrayErr := greenplum.NewGpArrayFromCatalog(conn.DB)
	if gpArrayErr != nil {
		return utils.LogAndReturnError(fmt.Errorf("loading cluster configuration: %w", gpArrayErr))
	}
	gplog.Debug("Loaded cluster configuration: %d segment pair(s), %d mirror(s)",
		len(gparray.SegmentPairs), len(gparray.GetMirrorSegments()))

	// Build per-host agent connections from the catalog-derived host list.
	// Using GetAgentClientConnection per host (rather than the shared s.DialAllAgents/
	// s.Conns) keeps connections local to this RPC invocation, avoids shared-state
	// mutation, and ensures they are properly closed via defer.
	// GetSegmentsByHost returns a deduplicated map keyed by hostname.
	var agentConns []*Connection
	defer func() {
		for _, c := range agentConns {
			if c != nil && c.Conn != nil {
				_ = c.Conn.Close()
			}
		}
	}()
	for host := range gparray.GetSegmentsByHost() {
		c, agentConnErr := s.GetAgentClientConnection(host)
		if agentConnErr != nil {
			return utils.LogAndReturnError(fmt.Errorf("connecting to agent on %s: %w", host, agentConnErr))
		}
		agentConns = append(agentConns, c)
	}

	// -- Validation ----------------------------------------------------------------

	gplog.Debug("Checking cluster has mirror segments")
	if !gparray.HasMirrors() {
		return utils.LogAndReturnError(fmt.Errorf("cluster has no mirrors; nothing to delete"))
	}

	// Fail early if any primary is down — deleting its mirror would leave that
	// content ID with no running segment, putting the cluster in an unrecoverable state.
	gplog.Debug("Checking all primary segments are up")
	for _, pair := range gparray.SegmentPairs {
		if pair.Primary == nil {
			return utils.LogAndReturnError(fmt.Errorf("cluster configuration error: segment pair has no primary segment"))
		}
		if pair.Primary.Status == constants.StatusDown {
			return utils.LogAndReturnError(fmt.Errorf(
				"primary segment content %d (dbid %d, host %s) is down; all primaries must be up before deleting mirrors",
				pair.Primary.Content, pair.Primary.Dbid, pair.Primary.Hostname))
		}
	}

	// checkPrimaryLiveness runs a distributed query to verify all primaries are
	// reachable, retries on transient failures (e.g. a failover in progress),
	// then re-reads the catalog to confirm the cluster is balanced.
	if err := checkPrimaryLiveness(stream.Context(), coordinatorDataDir, conn, &hubStream); err != nil {
		return utils.LogAndReturnError(err)
	}

	mirrors := gparray.GetMirrorSegments()
	gplog.Debug("Primary liveness check passed; cluster is balanced with %d mirror(s) to remove", len(mirrors))

	// Compute the FTS timeout from cluster GUCs now that we have a utility-mode conn.
	ftsTimeout := greenplum.GetFtsProbeTimeout(conn)
	gplog.Debug("FTS probe timeout: %v", ftsTimeout)

	// -- Validate: backup files in mirror directories (pre-stop, early exit) -------
	// This is the first validation step per the design doc RPC flow: check for backup
	// files BEFORE stopping mirrors so we can abort without any destructive action.
	// Skip validation only when the user explicitly passes --ignore-backup-files.

	if req.IgnoreBackupFiles {
		hubStream.StreamLogMsg("--ignore-backup-files specified: skipping backup file validation and proceeding with mirror removal", idl.LogLevel_WARNING)
	} else {
		gplog.Debug("Checking for backup files in mirror directories")
		if err := s.validateMirrorBackupFiles(stream.Context(), agentConns, mirrors); err != nil {
			return utils.LogAndReturnError(err)
		}
	}

	// -- Dry-run early exit (no persistent changes) --------------------------------

	if req.GetOptions().GetDryRun() {
		uniqueHosts := uniqueMirrorHosts(mirrors)
		if req.CatalogOnly {
			hubStream.StreamLogMsg(fmt.Sprintf(
				"Dry-run completed successfully (--catalog-only mode). Would remove %d mirror segment(s) across %d host(s) from catalog; data directories would be retained on disk. Run without --dry-run to apply.",
				len(mirrors), len(uniqueHosts)))
		} else {
			hubStream.StreamLogMsg(fmt.Sprintf(
				"Dry-run completed successfully. Would remove %d mirror segment(s) across %d host(s). Run without --dry-run to delete mirrors.",
				len(mirrors), len(uniqueHosts)))
		}
		hubStream.StreamDeleteMirrorsStatus(status)
		return nil
	}

	// -- Cache tablespace directory paths (pre-catalog, while catalog is intact) ---
	// GetTableSpaceLocations joins gp_segment_configuration on c.datadir — after
	// DeregisterAllMirrors runs the mirror rows are gone and the join returns nothing.
	// We cache here (before any catalog change) and persist to the state file so that
	// --clean recovery can also delete tablespace dirs without a live catalog query.
	//
	// NOTE: cacheMirrorTablespaceDirs opens its own non-utility (dispatcher) connection
	// because gp_tablespace_location() cannot run over a utility-mode connection.

	tsDirsByDbid := s.cacheMirrorTablespaceDirs(mirrors, coordinatorDataDir)

	// -- Write state file ----------------------------------------------------------
	// Serialise mirror list and tablespace cache into the state file so --clean can
	// recover both mirrors and tablespace dirs without a live catalog query.

	stateManager, smErr := newDeleteMirrorsStateManager(mirrors, tsDirsByDbid, req.CatalogOnly, coordinatorDataDir)
	if smErr != nil {
		return utils.LogAndReturnError(smErr)
	}
	defer func() {
		if stateManager != nil {
			_ = stateManager.Close()
		}
	}()

	// Interrupt / crash-recovery handler. gparray, mirrors, conn, and stateManager
	// are fully initialized by the time this goroutine can fire (they are set before
	// HandleRPCContextCancellation is called on this goroutine). mirrorsToStop,
	// pgHbaUpdated, and rollbackTriggered are set later on the main goroutine and
	// are protected by stateMu so the interrupt handler always reads a consistent value.
	//
	// rollbackTriggered prevents duplicate rollbacks when both the interrupt handler
	// and rollbackAndCleanup fire concurrently (e.g. Ctrl+C during WaitForMirrorsDown).
	// Whichever path acquires stateMu first sets rollbackTriggered=true and owns the
	// rollback; the other skips it immediately without blocking.
	var (
		catalogUpdated    = false
		pgHbaUpdated      = false
		rollbackTriggered = false
		stateMu           sync.Mutex
		mirrorsToStop     []greenplum.Segment
	)

	s.HandleRPCContextCancellation(stream.Context(), localCtx, func() {
		stateMu.Lock()
		if catalogUpdated {
			stateMu.Unlock()
			// Post-catalog: mirrors already removed from catalog; manual cleanup required.
			gplog.Info("Interrupt detected post-catalog. Mirrors have been removed from the catalog. " +
				"Any remaining replication slots and data directories must be cleaned up manually.")
			return
		}
		if rollbackTriggered {
			// rollbackAndCleanup already owns this rollback; do not run a second one.
			stateMu.Unlock()
			gplog.Debug("Interrupt handler: rollback already in progress, skipping duplicate")
			return
		}
		rollbackTriggered = true
		stopped := append([]greenplum.Segment(nil), mirrorsToStop...)
		hbaUpdated := pgHbaUpdated
		stateMu.Unlock() // release before blocking RPCs so main goroutine is not blocked

		gplog.Info("Interrupt detected pre-catalog. Performing in-memory rollback.")
		if rollbackErr := s.rollbackPreCatalog(context.Background(), agentConns, gparray, mirrors, stopped, coordinatorDataDir, hbaUpdated); rollbackErr != nil {
			msg := fmt.Sprintf("Rollback failed: %v. Run 'gpctl delete mirrors --clean' to recover.", rollbackErr)
			gplog.Error("%s", msg)
			hubStream.StreamLogMsg(msg, idl.LogLevel_WARNING)
			// Leave the state file intact so --clean can recover.
			return
		}

		if stateManager != nil {
			if cleanupErr := stateManager.Cleanup(); cleanupErr != nil {
				gplog.Warn("Failed to remove state file during interrupt rollback: %v", cleanupErr)
			}
			stateManager = nil
		}
	})

	// rollbackAndCleanup performs pre-catalog rollback and cleans the state file on
	// success. Rollback always uses context.Background() because stream.Context() may
	// already be cancelled when this is called (e.g. on Ctrl+C or RPC error).
	// State file is preserved when rollback fails so --clean can recover. It is only
	// deleted when rollback succeeds and the cluster is back to a consistent state.
	// Used to collapse the repeated rollback+cleanup+nil pattern at each error site.
	rollbackAndCleanup := func(errMsg string, cause error) error {
		gplog.Error("%s: %v. Performing rollback.", errMsg, cause)
		stateMu.Lock()
		if rollbackTriggered {
			// Interrupt handler already owns this rollback; skip to avoid duplicate.
			stateMu.Unlock()
			gplog.Debug("rollbackAndCleanup: rollback already triggered by interrupt handler, skipping")
			return utils.LogAndReturnError(fmt.Errorf("%s: %w", errMsg, cause))
		}
		rollbackTriggered = true
		hbaUpdated := pgHbaUpdated
		stopped := append([]greenplum.Segment(nil), mirrorsToStop...)
		stateMu.Unlock()
		if rbErr := s.rollbackPreCatalog(context.Background(), agentConns, gparray, mirrors, stopped, coordinatorDataDir, hbaUpdated); rbErr != nil {
			// Preserve state file on rollback failure so --clean can recover.
			msg := fmt.Sprintf("Rollback failed: %v. Run 'gpctl delete mirrors --clean' to recover.", rbErr)
			gplog.Error("%s", msg)
			hubStream.StreamLogMsg(msg, idl.LogLevel_WARNING)
		} else if stateManager != nil {
			_ = stateManager.Cleanup()
			stateManager = nil
		}
		return utils.LogAndReturnError(fmt.Errorf("%s: %w", errMsg, cause))
	}

	// -- Stop mirror segments -----------------------------------------------------
	// Use stopMirrorsIdempotent so that mirrors which crashed and left a stale
	// PID file (or were manually stopped) do not block the deletion. The catalog
	// status filter (status='u') is kept as an optimisation — mirrors already
	// marked down in catalog need no pg_ctl call at all. stopMirrorsIdempotent
	// handles the gap when the mirror is physically dead but catalog still shows 'u'.

	// Compute the set of mirrors to stop locally, then assign under stateMu so that
	// the interrupt handler goroutine cannot observe a partial write (data race fix).
	toStop := make([]greenplum.Segment, 0, len(mirrors))
	for _, m := range mirrors {
		if m.Status == constants.StatusUp {
			toStop = append(toStop, m)
		}
	}
	stateMu.Lock()
	mirrorsToStop = toStop
	stateMu.Unlock()

	gplog.Debug("%d of %d mirror(s) are up and need to be stopped; %d already down in catalog",
		len(mirrorsToStop), len(mirrors), len(mirrors)-len(mirrorsToStop))

	if len(mirrorsToStop) > 0 {
		hubStream.StreamLogMsg("Stopping mirror segments on all hosts")
		if err := s.stopMirrorsIdempotent(stream.Context(), agentConns, greenplumSegmentsToIDL(mirrorsToStop)); err != nil {
			return utils.LogAndReturnError(fmt.Errorf("stopping mirror segments: %w", err))
		}
		hubStream.StreamLogMsg("Mirror segments stopped successfully")
	} else {
		hubStream.StreamLogMsg("All mirror segments already down, skipping stop")
	}
	status.MirrorsStopped = int32(len(mirrorsToStop))

	// Persist the set of mirrors that were actually stopped so --clean can restart
	// exactly those segments (and not attempt to start mirrors that were already down).
	if putErr := stateManager.Put(stateKeyMirrorsStopped, mirrorsToStop); putErr != nil {
		gplog.Warn("Failed to persist mirrors_stopped to state file: %v", putErr)
	}

	// -- FTS probe and catalog confirmation ---------------------------------------
	// TriggerFtsProbe closes the catalog-lag that arises after pg_ctl stop calls:
	// mirrors are physically dead but FTS has not scanned yet, so catalog still
	// shows status='u'. It is skipped when len(mirrorsToStop)==0 because no stop
	// calls were made and the catalog is already consistent.
	// WaitForMirrorsDown is a cheap catalog-only poll and runs unconditionally
	// as a defensive check for any mirror silently transitioning 'd'→'u'.
	if len(mirrorsToStop) > 0 {
		hubStream.StreamLogMsg("Triggering FTS probe to verify mirrors are marked down in catalog")
		if err := greenplum.TriggerFtsProbe(coordinatorDataDir); err != nil {
			return rollbackAndCleanup("FTS probe", err)
		}
	} else {
		gplog.Debug("Skipping FTS probe: no mirrors were stopped; catalog already consistent")
	}
	if err := greenplum.WaitForMirrorsDown(stream.Context(), conn, ftsTimeout); err != nil {
		return rollbackAndCleanup("waiting for mirrors down in catalog", err)
	}
	hubStream.StreamLogMsg("All mirror segments confirmed down in catalog")
	gplog.Debug("Catalog confirmation complete; all %d mirror(s) show status='d'", len(mirrors))

	// -- Remove pg_hba.conf mirror entries on primaries ---------------------------

	hubStream.StreamLogMsg("Removing mirror replication entries from primary segment pg_hba.conf files")
	if err := s.updatePgHbaForMirrors(stream.Context(), agentConns, gparray, mirrors, true); err != nil {
		return rollbackAndCleanup("removing mirror pg_hba.conf entries", err)
	}
	// Mark pg_hba as updated under stateMu so the interrupt handler and
	// rollbackAndCleanup both read a consistent value.
	stateMu.Lock()
	pgHbaUpdated = true
	stateMu.Unlock()
	// Persist pg_hba_updated so --clean can restore pg_hba.conf entries if the hub
	// crashes between this point and the catalog commit.
	if putErr := stateManager.Put(stateKeyPgHbaUpdated, "true"); putErr != nil {
		gplog.Warn("Failed to persist pg_hba_updated to state file: %v", putErr)
	}
	hubStream.StreamLogMsg("Mirror replication entries removed from primary segment pg_hba.conf files")
	gplog.Debug("pg_hba.conf updated on %d primary segment(s); non-localhost replication entries removed", len(mirrors))

	// -- Catalog removal ----------------------------------------------------------

	hubStream.StreamLogMsg("Removing mirror segments from catalog")
	if err := greenplum.DeregisterAllMirrors(mirrors, conn); err != nil {
		return rollbackAndCleanup("removing mirrors from catalog", err)
	}

	// Mark catalog updated under stateMu so the interrupt handler sees a consistent
	// view: once this flag is set, rollback is no longer safe.
	stateMu.Lock()
	catalogUpdated = true
	if err := stateManager.Put(stateKeyCatalogUpdated, "true"); err != nil {
		gplog.Warn("Failed to update state file after catalog removal: %v", err)
	}
	stateMu.Unlock()
	status.CatalogEntriesRemoved = int32(len(mirrors))
	hubStream.StreamLogMsg("Mirror segments removed from catalog")
	gplog.Debug("%d mirror segment catalog entries removed; catalog is now in mirrorless state", len(mirrors))

	// -- Drop replication slots ---------------------------------------------------

	hubStream.StreamLogMsg("Dropping internal WAL replication slots on primary segments")
	gplog.Debug("Dropping WAL replication slots for %d mirror(s)", len(mirrors))
	slotsDropped := false
	if err := greenplum.DropAllMirrorReplicationSlots(coordinatorDataDir); err != nil {
		gplog.Warn("Some replication slots may not have been dropped: %v", err)
		status.Errors = append(status.Errors, fmt.Sprintf("dropping replication slots: %v", err))
	} else {
		slotsDropped = true
		status.SlotsDropped = int32(len(mirrors))
		hubStream.StreamLogMsg("Internal WAL replication slots dropped")
		gplog.Debug("WAL replication slots dropped for %d mirror(s)", len(mirrors))
	}

	// Only mark slots as dropped in the state file when they were actually dropped.
	// If the drop failed, slots_dropped=false is preserved so --clean can show the
	// replication slot SQL in its manual-cleanup guidance.
	if slotsDropped {
		if err := stateManager.Put(stateKeySlotsDropped, "true"); err != nil {
			gplog.Warn("Failed to update state file after slot drop: %v", err)
		}
	}

	// -- Delete data directories (skip if --catalog-only) -------------------------

	var failedDirMirrors []greenplum.Segment
	if !req.CatalogOnly {
		gplog.Debug("Deleting data and tablespace directories for %d mirror(s), batch size: %d, timeout: %v",
			len(mirrors), segmentBatchSize, dirTimeout)
		hubStream.StreamLogMsg("Deleting mirror data and tablespace directories")
		failedDirMirrors, _ = s.deleteMirrorDirectoriesWithTracking(stream.Context(), agentConns, &hubStream, mirrors, tsDirsByDbid, int64(segmentBatchSize), dirTimeout)
		for _, m := range failedDirMirrors {
			// Populate status.Errors for the CLI to display after the GUC block.
			// Format: "host:dir (content ID N)" — the CLI will render rm -rf hints.
			msg := fmt.Sprintf("directory deletion failed for %s:%s (content ID %d)", m.Hostname, m.DataDir, m.Content)
			status.Errors = append(status.Errors, msg)
			gplog.Warn("Directory deletion error (non-fatal): %s", msg)
		}
		if len(failedDirMirrors) > 0 {
			// Log the count on the hub side only; the CLI will render the full
			// per-directory summary after the GUC recommendations using status.Errors.
			gplog.Warn("%d of %d mirror data directories could not be deleted; see status errors for details",
				len(failedDirMirrors), len(mirrors))
		} else {
			status.DirectoriesDeleted = int32(len(mirrors))
			hubStream.StreamLogMsg("Mirror data directories deleted successfully")
			gplog.Debug("All %d mirror data directories deleted", len(mirrors))
		}
	} else {
		hubStream.StreamLogMsg(fmt.Sprintf(
			"Skipping directory deletion (--catalog-only); %d data directories retained on disk. To delete, SSH to each segment host and run: rm -rf <data-dir>",
			len(mirrors)))
	}

	// -- State file cleanup -------------------------------------------------------
	// Remove the state file when the run is fully complete with no directory failures.
	// Retain the state file on partial directory deletion failure so that running
	// --clean can provide the complete mirror directory listing for manual cleanup.

	if stateManager != nil && len(failedDirMirrors) == 0 {
		if err := stateManager.Cleanup(); err != nil {
			gplog.Warn("Failed to remove state file: %v", err)
		}
		stateManager = nil
	}

	hubStream.StreamDeleteMirrorsStatus(status)
	return nil
}

// rollbackPreCatalog reverses Phase 1 and Phase 2 work when an error occurs before the
// catalog transaction commits. stoppedMirrors is the subset of mirrors that were actually
// stopped by this operation (i.e. those that had status='u' when we began); mirrors that
// were already down before we started must not be restarted here.
//
// pgHbaUpdated must be true only when updatePgHbaForMirrors(remove=true) already ran.
// Passing false skips restoration, preventing duplicate pg_hba entries on early-failure
// rollback (e.g. after FTS failure, before pg_hba was ever modified).
//
// Rollback order matches the --clean path:
//  1. Restore pg_hba.conf first so mirrors can authenticate replication on startup.
//  2. Restart only the mirrors that this operation stopped.
//  3. Trigger FTS probe (non-fatal) so the coordinator re-detects the now-running mirrors.
func (s *Server) rollbackPreCatalog(ctx context.Context, conns []*Connection, gparray *greenplum.GpArray, mirrors []greenplum.Segment, stoppedMirrors []greenplum.Segment, coordinatorDataDir string, pgHbaUpdated bool) error {
	gplog.Debug("Starting pre-catalog rollback: pgHbaUpdated=%v stoppedMirrors=%d", pgHbaUpdated, len(stoppedMirrors))

	var errs []error

	// Step 1: restore pg_hba.conf FIRST so mirrors can auth replication on start.
	// Skip if pg_hba was never modified — would otherwise add duplicate entries.
	if pgHbaUpdated {
		if err := s.updatePgHbaForMirrors(ctx, conns, gparray, mirrors, false); err != nil {
			errs = append(errs, fmt.Errorf("restoring pg_hba.conf: %w", err))
		}
	} else {
		gplog.Debug("Rollback: pg_hba.conf was not modified; skipping restoration")
	}

	// Step 2: restart only mirrors that we stopped; skip ones already down before the run.
	if len(stoppedMirrors) > 0 {
		if err := s.startSegments(ctx, conns, greenplumSegmentsToIDL(stoppedMirrors)); err != nil {
			errs = append(errs, fmt.Errorf("restarting mirrors: %w", err))
		}
	}

	// Step 3: trigger FTS probe so the coordinator re-detects mirrors that came back up.
	// Runs only when mirrors were stopped; even on partial failure some mirrors may have
	// started successfully and need their catalog status updated to 'u'. Non-fatal.
	if len(stoppedMirrors) > 0 {
		if err := greenplum.TriggerFtsProbe(coordinatorDataDir); err != nil {
			gplog.Warn("Rollback: FTS probe failed (non-fatal): %v", err)
		}
	}

	return errors.Join(errs...)
}

// updatePgHbaForMirrors fans out UpdatePgHbaConfAndReload RPCs to all primary hosts.
//
// When remove=true: the agent removes ALL non-localhost 'host replication' entries from
// the primary's pg_hba.conf, regardless of whether they were written as IPs or hostnames
// (matching the gprecoverseg/seg_update_pg_hba.py is_stale_replication_entry semantics).
// No address collection from mirror agents is needed for this path.
//
// When remove=false (restore/rollback): the agent appends replication entries using the
// mirror host's current interface IPs (obtained via GetInterfaceAddrs RPC). The restore
// path always uses IPs and does not need to match the original format.
//
// conns are the per-host agent connections scoped to this RPC invocation (not s.Conns).
func (s *Server) updatePgHbaForMirrors(ctx context.Context, conns []*Connection, gparray *greenplum.GpArray, mirrors []greenplum.Segment, remove bool) error {
	// primaryPgHbaEntry holds the data directory and (for the restore path) the
	// set of mirror interface IPs that should be granted replication access.
	type primaryPgHbaEntry struct {
		hostname string
		pgdata   string
		addrs    map[string]struct{} // only populated for remove=false
	}

	// Build a deduplicated list of per-pgdata entries, keyed by (hostname+pgdata).
	// Using a composite key ensures that on single-node clusters (where multiple
	// primaries share the same hostname) every primary's pg_hba.conf is updated,
	// not just the first one encountered.
	type pgdataKey struct{ hostname, pgdata string }
	seen := make(map[pgdataKey]bool)
	var entries []*primaryPgHbaEntry

	for _, mirror := range mirrors {
		pair, err := gparray.GetSegmentPairForContent(mirror.Content)
		if err != nil {
			return fmt.Errorf("finding primary for content %d: %w", mirror.Content, err)
		}
		primary := pair.Primary
		key := pgdataKey{primary.Hostname, primary.DataDir}
		if seen[key] {
			continue
		}
		seen[key] = true
		entries = append(entries, &primaryPgHbaEntry{
			hostname: primary.Hostname,
			pgdata:   primary.DataDir,
			addrs:    make(map[string]struct{}),
		})
	}

	if !remove {
		// Pass 1 (restore only): collect interface IPs from every mirror host agent
		// and associate them with the paired primary's pg_hba entry.
		//
		// mirrorHostToPrimaryKeys maps mirror hostname -> set of (hostname,pgdata)
		// keys of the primaries whose mirrors live on that host. This allows the
		// fan-out below to correctly credit each mirror host's IPs only to the
		// primaries that paired with mirrors on that host.
		mirrorHostToPrimaryKeys := make(map[string][]pgdataKey)
		for _, m := range mirrors {
			pair, _ := gparray.GetSegmentPairForContent(m.Content)
			primary := pair.Primary
			key := pgdataKey{primary.Hostname, primary.DataDir}
			mirrorHostToPrimaryKeys[m.Hostname] = append(mirrorHostToPrimaryKeys[m.Hostname], key)
		}

		// Build a quick-lookup map so pass 1 can write into the right entry.
		entryByKey := make(map[pgdataKey]*primaryPgHbaEntry, len(entries))
		for _, e := range entries {
			entryByKey[pgdataKey{e.hostname, e.pgdata}] = e
		}

		var mu sync.Mutex
		if err := ExecuteRPC(conns, func(conn *Connection) error {
			primaryKeys, isMirrorHost := mirrorHostToPrimaryKeys[conn.Hostname]
			if !isMirrorHost {
				return nil
			}
			resp, err := conn.AgentClient.GetInterfaceAddrs(ctx, &idl.GetInterfaceAddrsRequest{})
			if err != nil {
				return utils.FormatGrpcError(fmt.Errorf("host %s: getting interface addresses: %w", conn.Hostname, err))
			}
			mu.Lock()
			defer mu.Unlock()
			for _, key := range primaryKeys {
				e := entryByKey[key]
				for _, ip := range resp.Addrs {
					e.addrs[ip] = struct{}{}
				}
			}
			return nil
		}); err != nil {
			return fmt.Errorf("collecting mirror interface addresses: %w", err)
		}
	}

	// Build a per-hostname index so Pass 2 can iterate entries for the connection's host.
	byHostname := make(map[string][]*primaryPgHbaEntry, len(entries))
	for _, e := range entries {
		byHostname[e.hostname] = append(byHostname[e.hostname], e)
	}

	// Pass 2: for each primary host agent, send one UpdatePgHbaConfAndReload RPC
	// per primary pgdata on that host. On single-node clusters this means multiple
	// RPCs per connection (one per segment), correctly updating all primaries.
	return ExecuteRPC(conns, func(conn *Connection) error {
		hostEntries, ok := byHostname[conn.Hostname]
		if !ok {
			return nil
		}
		return fanOutConcurrent(ctx, hostEntries, func(e *primaryPgHbaEntry) error {
			addrs := make([]string, 0, len(e.addrs))
			for a := range e.addrs {
				addrs = append(addrs, a)
			}
			_, err := conn.AgentClient.UpdatePgHbaConfAndReload(ctx, &idl.UpdatePgHbaConfRequest{
				Pgdata:      e.pgdata,
				Addrs:       addrs,
				Replication: true,
				Remove:      remove,
			})
			return utils.FormatGrpcError(err)
		})
	})
}

// startSegments starts all given segments concurrently (used for rollback after pre-catalog failure).
// Mirrors are started with -c gp_role=execute, matching how gpctl start handles mirror segments
// (see start_cluster.go). The gp_role=mirror value is not valid in GP 6.x.
func (s *Server) startSegments(ctx context.Context, conns []*Connection, segments []*idl.Segment) error {
	hostToSegs := groupSegmentsByHost(segments)

	return ExecuteRPC(conns, func(conn *Connection) error {
		return fanOutConcurrent(ctx, hostToSegs[conn.Hostname], func(seg *idl.Segment) error {
			_, err := conn.AgentClient.StartSegment(ctx, &idl.StartSegmentRequest{
				DataDir: seg.DataDirectory,
				Wait:    true,
				Options: "-c gp_role=execute",
				Timeout: constants.DefaultClusterStartTimeout,
			})
			return utils.FormatGrpcError(err)
		})
	})
}

// stopMirrorsIdempotent fans out StopSegment RPCs for the given mirrors, treating
// "already stopped" pg_ctl errors as non-fatal. This is intentionally scoped to
// the delete-mirrors operation where a segment that crashed (leaving a stale PID
// file) or was manually stopped beforehand must not block the deletion. Generic
// callers such as movesegments and rebalance use StopSegments directly, which
// propagates all errors.
func (s *Server) stopMirrorsIdempotent(ctx context.Context, conns []*Connection, mirrors []*idl.Segment) error {
	hostToSegs := groupSegmentsByHost(mirrors)

	return ExecuteRPC(conns, func(conn *Connection) error {
		segs := hostToSegs[conn.Hostname]
		if len(segs) == 0 {
			return nil
		}
		return fanOutConcurrent(ctx, segs, func(seg *idl.Segment) error {
			gplog.Debug("Stopping mirror segment at %s:%s", seg.HostName, seg.DataDirectory)
			_, err := conn.AgentClient.StopSegment(ctx, &idl.StopSegmentRequest{
				DataDir: seg.DataDirectory,
				Wait:    false,
				Mode:    constants.StopModeFast,
				Timeout: constants.DefaultStopTimeout,
			})
			if err != nil {
				grpcErr := utils.FormatGrpcError(err)
				if isAlreadyStoppedError(grpcErr) {
					gplog.Debug("Mirror segment at %s:%s already stopped — skipping", seg.HostName, seg.DataDirectory)
					return nil
				}
				return grpcErr
			}
			return nil
		})
	})
}

// isAlreadyStoppedError reports whether a pg_ctl stop error indicates the
// segment process is already gone. Four variants exist:
//   - "PID file ... does not exist": the data directory has no postmaster.pid —
//     the segment was shut down cleanly and the PID file was removed.
//   - "could not open PID file ...": some pg_ctl versions report it this way.
//   - "could not send stop signal ... No such process": the PID file exists but
//     references a dead process — the segment crashed and left a stale PID file.
//   - "directory ... does not exist": the data directory itself has been removed —
//     there is no process to stop, so deletion may proceed.
//
// All four conditions mean the segment is effectively down; mirror deletion may proceed.
func isAlreadyStoppedError(err error) bool {
	msg := err.Error()
	// pg_ctl produces different messages depending on version and state:
	// 1. "PID file ... does not exist" — segment was cleanly stopped; PID file removed.
	// 2. "could not open PID file ..." — some pg_ctl versions report it this way.
	// 3. "could not send stop signal ... No such process" — stale PID; segment crashed.
	// 4. "directory ... does not exist" — data directory was pre-deleted; nothing to stop.
	pidFileMissing := strings.Contains(msg, "PID file") && strings.Contains(msg, "does not exist")
	cannotOpenPID := strings.Contains(msg, "could not open PID file")
	stalePID := strings.Contains(msg, "could not send stop signal") && strings.Contains(msg, "No such process")
	dataDirMissing := strings.Contains(msg, "directory") && strings.Contains(msg, "does not exist")
	return pidFileMissing || cannotOpenPID || stalePID || dataDirMissing
}

// validateMirrorBackupFiles fans out DeleteMirrorSegments(validateBackupFiles=true,
// deleteDirectories=false) to all agent hosts. This is the first validation step,
// executed before stopping mirrors, so the operation aborts cleanly if backup files
// are detected without any destructive work having been done.
func (s *Server) validateMirrorBackupFiles(ctx context.Context, conns []*Connection, mirrors []greenplum.Segment) error {
	hostToSegs := groupMirrorSegmentInfoByHost(mirrors)
	ec := &errCollector{}

	if err := ExecuteRPC(conns, func(agentConn *Connection) error {
		segs, ok := hostToSegs[agentConn.Hostname]
		if !ok || ctx.Err() != nil {
			return nil
		}
		stream, err := agentConn.AgentClient.DeleteMirrorSegments(ctx, &idl.DeleteMirrorSegmentsRequest{
			Segments:            segs,
			ValidateBackupFiles: true,
			DeleteDirectories:   false,
		})
		if err != nil {
			return utils.FormatGrpcError(err)
		}
		// Drain the stream — validation-only calls send no progress messages.
		for {
			if _, recvErr := stream.Recv(); recvErr != nil {
				if recvErr != io.EOF {
					ec.add(fmt.Errorf("host %s: %w", agentConn.Hostname, utils.FormatGrpcError(recvErr)))
				}
				break
			}
		}
		return nil
	}); err != nil {
		ec.add(err)
	}

	return ec.join()
}

// cacheMirrorTablespaceDirs queries tablespace locations for all mirrors in a single
// round-trip while the catalog is still intact (before DeregisterAllMirrors).
// It returns a map from dbid to the list of tablespace directory paths on that
// segment's host.
//
// Must be called before catalog removal because the query joins
// gp_segment_configuration — once mirrors are deregistered the join returns 0 rows.
//
// Opens a dedicated non-utility (dispatcher) connection because
// gp_tablespace_location() cannot execute over a utility-mode coordinator connection.
func (s *Server) cacheMirrorTablespaceDirs(mirrors []greenplum.Segment, coordinatorDataDir string) map[int32][]string {
	empty := make(map[int32][]string)

	tsConn, err := greenplum.GetCoordinatorConn(context.Background(), coordinatorDataDir, constants.DefaultDatabase, false)
	if err != nil {
		gplog.Warn("Could not open non-utility connection to query tablespace locations: %v — tablespace dirs will not be deleted", err)
		return empty
	}
	defer func() {
		if tsConn != nil && tsConn.DB != nil {
			tsConn.DB.Close()
		}
	}()

	result, err := greenplum.GetAllMirrorTablespaceDirs(mirrors, tsConn)
	if err != nil {
		gplog.Warn("Could not query tablespace locations for mirrors: %v — tablespace dirs will not be deleted", err)
		return empty
	}
	return result
}

// deleteMirrorDirectories fans out DeleteMirrorSegments RPCs to every agent host that
// hosts at least one mirror. It uses the pre-cached tablespace directory map (queried
// before catalog removal) to include tablespace dirs in the deletion request.
// It streams per-segment progress bars with rich labels and a hub-level summary bar.
//
// Returns non-fatal per-host errors to the caller.
func (s *Server) deleteMirrorDirectories(
	ctx context.Context,
	conns []*Connection,
	hubStream *HubStream,
	mirrors []greenplum.Segment,
	tsDirsByDbid map[int32][]string,
	segmentBatchSize, dirTimeout int64,
) []error {
	// Build per-host segment info using the pre-cached tablespace map.
	// Also build a base-directory → rich-label map for progress bar labelling.
	hostToSegs := make(map[string][]*idl.MirrorSegmentInfo)
	baseToLabel := make(map[string]string) // agentLabel → human-readable label

	for _, mirror := range mirrors {
		richLabel := fmt.Sprintf("%s:%s (Content ID %d)", mirror.Hostname, mirror.DataDir, mirror.Content)
		baseToLabel[fmt.Sprintf("removing %s", filepath.Base(mirror.DataDir))] = richLabel

		tsDirs := tsDirsByDbid[int32(mirror.Dbid)]
		for _, tsDir := range tsDirs {
			tsLabel := fmt.Sprintf("%s:%s (Content ID %d tablespace)", mirror.Hostname, tsDir, mirror.Content)
			baseToLabel[fmt.Sprintf("removing %s", filepath.Base(tsDir))] = tsLabel
		}

		hostToSegs[mirror.Hostname] = append(hostToSegs[mirror.Hostname], &idl.MirrorSegmentInfo{
			Dbid:                  int32(mirror.Dbid),
			ContentId:             int32(mirror.Content),
			DataDirectory:         mirror.DataDir,
			TablespaceDirectories: tsDirs,
		})
	}

	totalMirrors := int32(len(mirrors))
	var completedCountMu sync.Mutex
	completedSegs := 0
	ec := &errCollector{}

	// advanceHubBar increments the hub-level summary counter and streams the hub bar.
	// Called at most once per per-segment bar to avoid duplicate increments.
	advanceHubBar := func() {
		completedCountMu.Lock()
		completedSegs++
		n := completedSegs
		completedCountMu.Unlock()
		hubStream.StreamProgressMsg("Removing mirror segments:", n, int(totalMirrors))
	}

	// richLabel returns the human-readable label for a progress bar, falling back
	// to the agent's label if no mapping is found.
	richLabel := func(agentLabel string) string {
		if l, ok := baseToLabel[agentLabel]; ok {
			return l
		}
		return agentLabel
	}

	if err := ExecuteRPC(conns, func(agentConn *Connection) error {
		segs, ok := hostToSegs[agentConn.Hostname]
		if !ok || ctx.Err() != nil {
			return nil // host has no mirrors
		}

		deleteStream, err := agentConn.AgentClient.DeleteMirrorSegments(ctx, &idl.DeleteMirrorSegmentsRequest{
			Segments:          segs,
			DeleteDirectories: true,
			SegmentBatchSize:  int32(segmentBatchSize),
			TimeoutSeconds:    dirTimeout,
		})
		if err != nil {
			return utils.FormatGrpcError(err)
		}

		// Track completed per-segment progress bars to advance the hub summary bar exactly once.
		completedLabels := make(map[string]bool)

		for {
			reply, recvErr := deleteStream.Recv()
			if recvErr != nil {
				if recvErr != io.EOF {
					ec.add(fmt.Errorf("stream from %s: %w", agentConn.Hostname, recvErr))
				}
				break
			}
			if p := reply.GetProgressMsg(); p != nil {
				label := richLabel(p.GetLabel())
				hubStream.StreamProgressMsg(label, int(p.GetCurrent()), int(p.GetTotal()))
				// Advance the hub summary bar exactly once per mirror segment
				// data directory (not per tablespace directory). Tablespace
				// directories are labelled with "(Content ID N tablespace)" so
				// we skip them to avoid printing "Removing mirror segments: N/N"
				// multiple times when tablespaces are present.
				if p.GetTotal() > 0 && p.GetCurrent() == p.GetTotal() &&
					!completedLabels[label] && !strings.Contains(label, "tablespace") {
					completedLabels[label] = true
					// Total==1 is the synthetic sentinel emitted by RemoveDirectoryWithProgress
					// when the path was already absent — no real files were deleted.
					if p.GetTotal() == 1 {
						hubStream.StreamLogMsg(
							fmt.Sprintf("%s: directory already absent, skipped", label),
							idl.LogLevel_DEBUG)
					}
					advanceHubBar()
				}
			}
		}
		return nil
	}); err != nil {
		ec.add(err)
	}

	return ec.slice()
}

// identifyFailedMirrors maps deletion errors back to the specific mirror segments that
// failed. The agent embeds "content=<N>" in its per-segment error messages, which lets
// the hub attribute each failure to the exact segment rather than the whole host.
//
// See deleteSegmentDirectories in the agent: errors are formatted as
// "content=<N> dbid=<M>: data directory <path> still exists ...".
// The hub's ExecuteRPC wraps them as "stream from <hostname>: ...".
func identifyFailedMirrors(mirrors []greenplum.Segment, errs []error) []greenplum.Segment {
	if len(errs) == 0 {
		return nil
	}

	// Build lookup indexes.
	contentToMirror := make(map[int32]greenplum.Segment, len(mirrors))
	hostToMirrors := make(map[string][]greenplum.Segment, len(mirrors))
	for _, m := range mirrors {
		contentToMirror[int32(m.Content)] = m
		hostToMirrors[m.Hostname] = append(hostToMirrors[m.Hostname], m)
	}

	failedContentSet := make(map[int32]bool)
	failedHostSet := make(map[string]bool)

	for _, e := range errs {
		errStr := e.Error()
		// Primary strategy: extract "content=<N>" tokens. The agent formats
		// per-segment errors as "content=<N> dbid=<M>: ..." so all failing content
		// IDs are present in the combined error string.
		// We scan only the *leading* digit run after each "content=" split to avoid
		// matching stray digits elsewhere (e.g. port numbers in "sdw1").
		for _, part := range strings.Split(errStr, "content=") {
			end := 0
			for end < len(part) && part[end] >= '0' && part[end] <= '9' {
				end++
			}
			if end == 0 {
				continue // no leading digits after "content="
			}
			n, err := strconv.ParseInt(part[:end], 10, 32)
			if err != nil {
				continue
			}
			if _, ok := contentToMirror[int32(n)]; ok {
				failedContentSet[int32(n)] = true
			}
		}
	}

	// Fallback strategy: if no content IDs were found across ALL errors, blame by hostname.
	// This check is intentionally post-loop so that a mix of errors — some with content IDs
	// and some without — does not incorrectly trigger host-blame while content IDs exist.
	if len(failedContentSet) == 0 {
		for _, e := range errs {
			errStr := e.Error()
			for host := range hostToMirrors {
				if strings.Contains(errStr, host) {
					failedHostSet[host] = true
					break
				}
			}
		}
	}

	// Build the result using the most-specific attribution available.
	if len(failedContentSet) > 0 {
		var failed []greenplum.Segment
		for content := range failedContentSet {
			failed = append(failed, contentToMirror[content])
		}
		return failed
	}
	if len(failedHostSet) > 0 {
		var failed []greenplum.Segment
		for host := range failedHostSet {
			failed = append(failed, hostToMirrors[host]...)
		}
		return failed
	}
	// Last resort: blame everything to avoid leaving directories untracked.
	return mirrors
}

// deleteMirrorDirectoriesWithTracking is the tracked variant of deleteMirrorDirectories.
// It returns the subset of mirrors whose directories could not be deleted, in addition
// to the raw errors, so the caller can report and log accurate per-segment information.
//
// Error attribution strategy (most-specific first):
//  1. Agent errors embed "content=<N>" — parse these to identify exact failing segments.
//  2. If content IDs can be extracted, only those mirrors are blamed.
//  3. If no content ID is found in any error, fall back to host-level blame (hostname
//     appears in "stream from <hostname>: ..." errors), blaming all mirrors on the host.
//  4. Last resort: blame all mirrors to avoid leaving any directory untracked.
func (s *Server) deleteMirrorDirectoriesWithTracking(
	ctx context.Context,
	conns []*Connection,
	hubStream *HubStream,
	mirrors []greenplum.Segment,
	tsDirsByDbid map[int32][]string,
	segmentBatchSize, dirTimeout int64,
) ([]greenplum.Segment, []error) {
	errs := s.deleteMirrorDirectories(ctx, conns, hubStream, mirrors, tsDirsByDbid, segmentBatchSize, dirTimeout)
	if len(errs) == 0 {
		return nil, nil
	}

	return identifyFailedMirrors(mirrors, errs), errs
}

// newDeleteMirrorsStateManager creates and populates the state file with the
// initial state required by --clean recovery. All keys are written atomically
// before any destructive action so that a hub crash at any later point leaves a
// recoverable state.
func newDeleteMirrorsStateManager(mirrors []greenplum.Segment, tsDirsByDbid map[int32][]string, catalogOnly bool, masterDataDir string) (*program.StateManager, error) {
	sm, err := program.NewStateManager(constants.GpctlDeleteMirrorsStateFile, true)
	if err != nil {
		return nil, fmt.Errorf("creating state file: %w", err)
	}

	catalogOnlyVal := "false"
	if catalogOnly {
		catalogOnlyVal = "true"
	}

	writes := []struct {
		key string
		val interface{}
	}{
		{stateKeyMirrors, mirrors},
		{stateKeyTablespaceDirs, tsDirsByDbid},
		{stateKeyCatalogUpdated, "false"},
		{stateKeySlotsDropped, "false"},
		{stateKeyCatalogOnly, catalogOnlyVal},
		// mirrors_stopped is initially empty; updated after stopMirrorsIdempotent.
		{stateKeyMirrorsStopped, []greenplum.Segment{}},
		// pg_hba_updated is initially false; updated after updatePgHbaForMirrors(remove=true).
		{stateKeyPgHbaUpdated, "false"},
		// master_data_dir is persisted so --clean can connect without relying on MASTER_DATA_DIRECTORY env var.
		{stateKeyMasterDataDir, masterDataDir},
	}
	for _, w := range writes {
		if putErr := sm.Put(w.key, w.val); putErr != nil {
			_ = sm.Close()
			return nil, fmt.Errorf("writing %s to state file: %w", w.key, putErr)
		}
	}
	return sm, nil
}

// uniqueMirrorHosts returns the deduplicated list of hostnames from a mirror slice.
func uniqueMirrorHosts(mirrors []greenplum.Segment) []string {
	seen := make(map[string]bool)
	var hosts []string
	for _, m := range mirrors {
		if !seen[m.Hostname] {
			seen[m.Hostname] = true
			hosts = append(hosts, m.Hostname)
		}
	}
	return hosts
}

// livenessRetryInterval is the pause between consecutive primary liveness probe
// attempts. Exposed as a variable (not a const) so unit tests can set it to zero
// and avoid real sleeps.
var livenessRetryInterval = 5 * time.Second

// checkPrimaryLiveness verifies that all primary segments are reachable and that
// the cluster is balanced before delete mirrors proceeds. It retries up to
// livenessRetries times so that delete mirrors does not permanently fail if a
// failover is in progress when the command is issued.
//
// Step 1: run a distributed query with retries to verify primary connectivity.
// Step 2: re-read the catalog for a fresh balance view after retries settle.
//
// conn is the open utility-mode coordinator connection used to re-read the catalog.
// stream is used to forward retry warnings to the CLI; pass nil in unit tests.
func checkPrimaryLiveness(ctx context.Context, coordinatorDataDir string, conn *utils.DBConnWithContext, stream hubStreamer) error {
	const livenessRetries = 3

	gplog.Debug("Starting primary liveness probe (max %d attempts, interval %s)", livenessRetries, livenessRetryInterval)

	var livenessErr error
	for attempt := 1; attempt <= livenessRetries; attempt++ {
		livenessErr = verifyPrimaryConnectivity(ctx, coordinatorDataDir)
		if livenessErr == nil {
			gplog.Debug("Primary liveness probe passed on attempt %d/%d", attempt, livenessRetries)
			break
		}
		gplog.Debug("Primary liveness check attempt %d/%d failed: %v", attempt, livenessRetries, livenessErr)
		if attempt < livenessRetries {
			msg := fmt.Sprintf("Primary connectivity check failed (attempt %d/%d); retrying in %s (a failover may be in progress)",
				attempt, livenessRetries, livenessRetryInterval)
			gplog.Info("%s", msg)
			if stream != nil {
				stream.StreamLogMsg(msg, idl.LogLevel_WARNING)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(livenessRetryInterval):
			}
		}
	}
	if livenessErr != nil {
		return fmt.Errorf("one or more primary segments are unreachable after %d attempts; resolve primary connectivity before retrying",
			livenessRetries)
	}

	// Step 2: re-read the catalog for a fresh balance view.
	// The gparray snapshot from the start of the RPC may be stale if a failover
	// completed while we were retrying the liveness probe.
	gplog.Debug("Re-reading cluster configuration to check balance after liveness confirmation")
	freshArray, err := greenplum.NewGpArrayFromCatalog(conn.DB)
	if err != nil {
		return fmt.Errorf("re-reading cluster configuration for balance check: %w", err)
	}

	gplog.Debug("Checking cluster is balanced")
	for _, pair := range freshArray.SegmentPairs {
		if pair.Primary == nil {
			return fmt.Errorf("cluster configuration error: segment pair has no primary segment")
		}
		if pair.Primary.PreferredRole != pair.Primary.Role {
			return fmt.Errorf(
				"cluster is not balanced: segment content %d (dbid %d, host %s) is acting as primary but has preferred role mirror; "+
					"recover any failed segments with 'gprecoverseg', then rebalance the cluster with 'gprecoverseg -r' before deleting mirrors",
				pair.Primary.Content, pair.Primary.Dbid, pair.Primary.Hostname)
		}
	}

	gplog.Debug("Primary liveness check passed; cluster is balanced with %d segment pair(s)", len(freshArray.SegmentPairs))
	return nil
}

// verifyPrimaryConnectivity opens a non-utility (dispatcher) connection and runs a
// gp_dist_random query that routes to every primary segment. If any primary is
// unreachable the query fails, detecting double-fault scenarios before any destructive
// action is taken. A new connection is opened per attempt because non-utility connections
// must not be held open during the operation (they take shared locks).
func verifyPrimaryConnectivity(ctx context.Context, coordinatorDataDir string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	conn, err := greenplum.GetCoordinatorConn(ctx, coordinatorDataDir, constants.DefaultDatabase, false)
	if err != nil {
		return fmt.Errorf("failed to connect to master: %w", err)
	}
	defer conn.DB.Close()

	// gp_dist_random routes the query to every primary segment. If any primary is
	// unreachable, the query fails, letting us detect connectivity issues before
	// proceeding with any destructive action.
	if _, err = conn.DB.ExecContext(ctx, "SELECT 1 FROM gp_dist_random('pg_catalog.gp_id') LIMIT 1"); err != nil {
		return fmt.Errorf("one or more primary segments are unreachable: %w", err)
	}
	return nil
}

// greenplumSegmentsToIDL converts a slice of greenplum.Segment to []*idl.Segment.
func greenplumSegmentsToIDL(segs []greenplum.Segment) []*idl.Segment {
	result := make([]*idl.Segment, 0, len(segs))
	for _, s := range segs {
		result = append(result, &idl.Segment{
			Dbid:          int32(s.Dbid),
			Contentid:     int32(s.Content),
			HostName:      s.Hostname,
			HostAddress:   s.Address,
			Port:          int32(s.Port),
			DataDirectory: s.DataDir,
		})
	}
	return result
}
