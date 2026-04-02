package hub

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"google.golang.org/grpc/codes"
	grpcStatus "google.golang.org/grpc/status"
)

// CleanDeleteMirrors is the Hub RPC handler for `gpctl delete mirrors --clean`.
// It reads the state file left by a previous (crashed or interrupted) DeleteMirrors
// invocation and performs recovery:
//
//   - State file absent: nothing to clean; returns informational message.
//   - catalog_updated=false: hub crashed pre-catalog; backward rollback:
//     restore pg_hba.conf (if pgHbaUpdated=true) → restart stopped mirrors → FTS probe.
//   - catalog_updated=true, slots_dropped=false: drop slots + delete directories; delete state file.
//   - catalog_updated=true, slots_dropped=true: delete directories only; delete state file.
func (s *Server) CleanDeleteMirrors(ctx context.Context, _ *idl.CleanDeleteMirrorsRequest) (*idl.CleanDeleteMirrorsReply, error) {
	gplog.Info("CleanDeleteMirrors: starting state-file-driven recovery")

	// Locate the state file.
	stateFilepath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		return nil, fmt.Errorf("getting state file path: %w", err)
	}

	if _, statErr := os.Stat(stateFilepath); os.IsNotExist(statErr) {
		return nil, grpcStatus.Error(codes.NotFound, constants.MirrorDeleteCleanOutputMsg)
	}

	stateManager, err := program.NewStateManager(constants.GpctlDeleteMirrorsStateFile, true)
	if err != nil {
		return nil, fmt.Errorf("opening state file: %w", err)
	}
	defer func() {
		if stateManager != nil {
			_ = stateManager.Close()
		}
	}()

	// Read state flags.
	catalogUpdatedStr, _ := stateManager.Get(stateKeyCatalogUpdated)
	slotsDroppedStr, _ := stateManager.Get(stateKeySlotsDropped)
	catalogOnlyStr, _ := stateManager.Get(stateKeyCatalogOnly)
	pgHbaUpdatedStr, _ := stateManager.Get(stateKeyPgHbaUpdated)
	catalogUpdated := catalogUpdatedStr == "true"
	slotsDropped := slotsDroppedStr == "true"
	catalogOnly := catalogOnlyStr == "true"
	pgHbaUpdated := pgHbaUpdatedStr == "true"

	// masterDataDir is read from the state file (persisted at run start) so that
	// --clean is self-contained and does not rely on MASTER_DATA_DIRECTORY being set
	// in the hub process environment (not guaranteed for remote or API-driven invocations).
	// Fall back to MASTER_DATA_DIRECTORY env var for state files written by older versions
	// that did not persist this key.
	masterDataDir, _ := stateManager.Get(stateKeyMasterDataDir)
	if masterDataDir == "" {
		masterDataDir = os.Getenv("MASTER_DATA_DIRECTORY")
	}

	// Restore the mirror list and cached tablespace dirs from state.
	var mirrors []greenplum.Segment
	if err := stateManager.GetObject(stateKeyMirrors, &mirrors); err != nil {
		return nil, fmt.Errorf("reading mirrors from state file: %w", err)
	}

	// Read mirrors_stopped: the subset that were actually stopped by this operation.
	// Fall back to all mirrors if the key is absent (older state file format).
	var stoppedMirrors []greenplum.Segment
	if err := stateManager.GetObject(stateKeyMirrorsStopped, &stoppedMirrors); err != nil {
		gplog.Warn("CleanDeleteMirrors: could not read mirrors_stopped from state file; falling back to full mirror list: %v", err)
		stoppedMirrors = mirrors
	}

	var tsDirsByDbid map[int32][]string
	if err := stateManager.GetObject(stateKeyTablespaceDirs, &tsDirsByDbid); err != nil {
		gplog.Warn("CleanDeleteMirrors: could not read tablespace_dirs from state file (non-fatal): %v", err)
		tsDirsByDbid = make(map[int32][]string)
	}

	gplog.Info("CleanDeleteMirrors: catalogUpdated=%v slotsDropped=%v catalogOnly=%v pgHbaUpdated=%v mirrors=%d stoppedMirrors=%d",
		catalogUpdated, slotsDropped, catalogOnly, pgHbaUpdated, len(mirrors), len(stoppedMirrors))

	if !catalogUpdated {
		// Backward recovery: hub crashed pre-catalog. We need an agent connection
		// and coordinator connection to restart mirrors and restore pg_hba.conf.
		return s.cleanDeleteMirrorsPreCatalog(ctx, mirrors, stoppedMirrors, pgHbaUpdated, masterDataDir, stateManager)
	}

	// For a --catalog-only run that completed successfully the state file is removed
	// at the end of DeleteMirrors, so --clean should never see this path for a
	// completed catalog-only run. However, if the hub crashed after the catalog
	// transaction but before state-file cleanup (an extremely narrow window), we
	// must NOT delete directories — the user chose to keep them. Drop any remaining
	// replication slots and clean up the state file.
	if catalogOnly {
		gplog.Info("CleanDeleteMirrors: original run used --catalog-only; skipping directory deletion")
		if !slotsDropped {
			if dropErr := greenplum.DropAllMirrorReplicationSlots(masterDataDir); dropErr != nil {
				gplog.Warn("CleanDeleteMirrors: slot drop had errors (continuing): %v", dropErr)
			} else {
				gplog.Info("CleanDeleteMirrors: replication slots dropped")
			}
		}
		if err := stateManager.Cleanup(); err != nil {
			gplog.Warn("CleanDeleteMirrors: failed to remove state file: %v", err)
		}
		stateManager = nil
		return &idl.CleanDeleteMirrorsReply{
			Message: "Catalog-only recovery complete. Replication slots dropped. Data directories were intentionally left on disk.",
		}, nil
	}

	// Post-catalog: mirrors have already been removed from the catalog.
	// --clean does not perform forward recovery (dropping slots, deleting directories).
	// Build an actionable per-directory listing from the state file so the user
	// knows exactly what to remove manually without having to consult the catalog.

	var sb strings.Builder
	sb.WriteString("Mirrors have been removed from the catalog. Rollback is not possible.\n")
	if !catalogOnly {
		sb.WriteString("If the following data directories still exist on segment hosts, remove them manually:\n")
		// Group mirrors by hostname for a cleaner per-host display. Sort hosts for
		// deterministic output.
		byHost := make(map[string][]greenplum.Segment)
		for _, m := range mirrors {
			byHost[m.Hostname] = append(byHost[m.Hostname], m)
		}
		hosts := make([]string, 0, len(byHost))
		for h := range byHost {
			hosts = append(hosts, h)
		}
		sort.Strings(hosts)
		for _, host := range hosts {
			sb.WriteString(fmt.Sprintf("\n  On host %s:\n", host))
			for _, m := range byHost[host] {
				sb.WriteString(fmt.Sprintf("    rm -rf '%s'  # content=%d dbid=%d\n",
					m.DataDir, m.Content, m.Dbid))
				for _, tsDir := range tsDirsByDbid[int32(m.Dbid)] {
					sb.WriteString(fmt.Sprintf("    rm -rf '%s'  # content=%d tablespace\n",
						tsDir, m.Content))
				}
			}
		}
		sb.WriteString("\n")
	}
	if !slotsDropped {
		sb.WriteString("If replication slots still exist, drop them manually on each primary segment:\n")
		sb.WriteString("  SELECT pg_drop_replication_slot(slot_name) FROM pg_replication_slots WHERE slot_type = 'physical';\n")
	}

	if err := stateManager.Cleanup(); err != nil {
		gplog.Warn("CleanDeleteMirrors: failed to remove state file: %v", err)
	}
	stateManager = nil

	return &idl.CleanDeleteMirrorsReply{Message: sb.String()}, nil
}

// cleanDeleteMirrorsPreCatalog rolls back a pre-catalog crash.
//
// Recovery order mirrors rollbackPreCatalog exactly:
//  1. If pgHbaUpdated=true, restore mirror replication entries in pg_hba.conf on primaries
//     (mirrors must be able to accept replication connections once they start).
//  2. Restart only the mirrors listed in stoppedMirrors (those running before the operation).
//  3. Trigger FTS probe so the coordinator re-detects the now-running mirrors.
//     The probe must come after start so FTS finds listening mirrors and marks them 'u'.
//
// mirrors is the full mirror list (used for pg_hba.conf restoration).
// stoppedMirrors is the subset that was actually stopped by the interrupted run.
func (s *Server) cleanDeleteMirrorsPreCatalog(ctx context.Context, mirrors, stoppedMirrors []greenplum.Segment, pgHbaUpdated bool, masterDataDir string, sm *program.StateManager) (*idl.CleanDeleteMirrorsReply, error) {
	gplog.Info("CleanDeleteMirrors: performing pre-catalog backward recovery: pgHbaUpdated=%v stoppedMirrors=%d",
		pgHbaUpdated, len(stoppedMirrors))

	// Build per-host connections from the mirrors list saved in the state file.
	// This avoids relying on s.Conns (which reflects the hub's current configured
	// hostnames and may differ from the hosts in the interrupted run, and is shared
	// with other RPC handlers that can overwrite it concurrently).
	uniqueHosts := make(map[string]struct{})
	for _, m := range mirrors {
		uniqueHosts[m.Hostname] = struct{}{}
	}

	var conns []*Connection
	defer func() {
		for _, c := range conns {
			if c.Conn != nil {
				if cerr := c.Conn.Close(); cerr != nil {
					gplog.Debug("CleanDeleteMirrors: failed to close connection to %s: %v", c.Hostname, cerr)
				}
			}
		}
	}()
	for host := range uniqueHosts {
		conn, connErr := s.GetAgentClientConnection(host)
		if connErr != nil {
			return nil, fmt.Errorf("connecting to agent on host %s: %w", host, connErr)
		}
		conns = append(conns, conn)
	}

	var errs []error

	// Step 1: restore pg_hba.conf only if it was modified by the interrupted run.
	var gparray *greenplum.GpArray
	if pgHbaUpdated {
		conn, connErr := greenplum.GetCoordinatorConn(ctx, masterDataDir, constants.DefaultDatabase, true)
		if connErr != nil {
			gplog.Warn("CleanDeleteMirrors: cannot connect to coordinator for pg_hba.conf restoration: %v", connErr)
		} else {
			defer conn.DB.Close()
			var gpArrayErr error
			gparray, gpArrayErr = greenplum.NewGpArrayFromCatalog(conn.DB)
			if gpArrayErr != nil {
				gplog.Warn("CleanDeleteMirrors: cannot load GpArray for pg_hba.conf restoration: %v", gpArrayErr)
				gparray = nil
			}
		}
		if gparray != nil {
			gplog.Info("CleanDeleteMirrors: restoring mirror replication entries in pg_hba.conf")
			if restoreErr := s.updatePgHbaForMirrors(ctx, conns, gparray, mirrors, false); restoreErr != nil {
				errs = append(errs, fmt.Errorf("restoring pg_hba.conf: %w", restoreErr))
			}
		}
	} else {
		gplog.Info("CleanDeleteMirrors: pg_hba.conf was not modified; skipping restoration")
	}

	// Step 2: restart only mirrors that were stopped by the interrupted operation.
	if len(stoppedMirrors) > 0 {
		if startErr := s.startSegments(ctx, conns, greenplumSegmentsToIDL(stoppedMirrors)); startErr != nil {
			errs = append(errs, fmt.Errorf("restarting mirrors: %w", startErr))
		}
	} else {
		gplog.Info("CleanDeleteMirrors: no mirrors were stopped by the interrupted operation; skipping restart")
	}

	// Step 3: trigger FTS probe after mirrors are started so the coordinator
	// re-probes the now-running mirrors and updates their status back to 'u'.
	// Runs only when mirrors were stopped (or attempted to be restarted); partial
	// start failures may leave some mirrors running that need catalog detection.
	// Non-fatal: if it fails, FTS will pick up the change on its next regular cycle.
	if len(stoppedMirrors) > 0 {
		if ftsErr := greenplum.TriggerFtsProbe(masterDataDir); ftsErr != nil {
			gplog.Warn("CleanDeleteMirrors: FTS probe after mirror restart failed (non-fatal): %v", ftsErr)
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}

	if err := sm.Cleanup(); err != nil {
		gplog.Warn("CleanDeleteMirrors: failed to remove state file: %v", err)
	}
	sm = nil

	return &idl.CleanDeleteMirrorsReply{Message: "Pre-catalog rollback complete. Mirrors have been restarted."}, nil
}
