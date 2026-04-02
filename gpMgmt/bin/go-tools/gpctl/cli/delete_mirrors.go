package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"google.golang.org/grpc/codes"
	grpcStatus "google.golang.org/grpc/status"
)

var (
	deleteMirrorsDryRun        bool
	deleteMirrorsCatalogOnly   bool
	deleteMirrorsClean         bool
	deleteMirrorsIgnoreBackups bool
	deleteMirrorsSegmentBatch  int32
	deleteMirrorsTimeout       string
)

// deleteCmd returns the parent "gpctl delete" command group.
func deleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete cluster components from a Greenplum cluster",
		Long:  "Manage deletion of Greenplum cluster components",
	}
	cmd.AddCommand(deleteMirrorsCmd())
	return cmd
}

// deleteMirrorsCmd returns the "gpctl delete mirrors" subcommand.
func deleteMirrorsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mirrors",
		Short: "Remove all mirror segments from a Greenplum cluster",
		Long: `Remove all mirror segments from a running Greenplum cluster, converting it
to a mirrorless (primary-only) configuration.

WARNING: This operation is DESTRUCTIVE and IRREVERSIBLE once confirmed.
Mirror data directories will be permanently deleted and replication slots dropped.
A cluster restart is required after the operation completes.`,
		Example: `  Remove all mirror segments
    $ gpctl delete mirrors

  Preview what would happen without making changes
    $ gpctl delete mirrors --dry-run

  Remove mirrors from catalog only; keep data directories on disk
    $ gpctl delete mirrors --catalog-only

  Resume or roll back a previously interrupted delete operation
    $ gpctl delete mirrors --clean

  Skip backup-file check and force directory deletion
    $ gpctl delete mirrors --ignore-backup-files

  Control concurrent mirror segment deletions per host
    $ gpctl delete mirrors --segment-batch-size 8

  Set per-segment-data-directory deletion timeout to 4 hours
    $ gpctl delete mirrors --timeout 4h`,
		Args: cobra.NoArgs,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return validateDeleteMirrorsCmdFlags(cmd)
		},
		Run: func(cmd *cobra.Command, args []string) {
			if err := runDeleteMirrorsCmd(cmd); err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	cmd.Flags().BoolVar(&deleteMirrorsDryRun, "dry-run", false, "Validate and preview without making changes")
	cmd.Flags().BoolVar(&deleteMirrorsCatalogOnly, "catalog-only", false, "Remove mirrors from catalog and stop segments; keep data directories on disk")
	cmd.Flags().BoolVar(&deleteMirrorsClean, "clean", false,
		"Resume a previously interrupted delete mirrors operation (rolls back pre-catalog or completes post-catalog recovery)")
	cmd.Flags().BoolVar(&deleteMirrorsIgnoreBackups, "ignore-backup-files", false, "Proceed even when backup files are detected in mirror directories")
	cmd.Flags().Int32Var(&deleteMirrorsSegmentBatch, "segment-batch-size", constants.DefaultDeleteMirrorsSegmentBatchSize,
		"Maximum number of mirror segments to delete concurrently per agent host (valid range: 1-128, default 16)")
	cmd.Flags().StringVar(&deleteMirrorsTimeout, "timeout", "2h",
		"Per-segment-data-directory deletion timeout (e.g. 30m, 2h, 4h30m)")

	return cmd
}

// validateDeleteMirrorsCmdFlags checks that mutually exclusive flags are not combined.
func validateDeleteMirrorsCmdFlags(cmd *cobra.Command) error {
	if deleteMirrorsClean && deleteMirrorsDryRun {
		return fmt.Errorf("cannot use --clean and --dry-run together")
	}
	if deleteMirrorsClean && deleteMirrorsCatalogOnly {
		return fmt.Errorf("cannot use --clean and --catalog-only together")
	}
	// --dry-run and --catalog-only together is valid: it previews what a
	// catalog-only run would do without making any changes.
	if deleteMirrorsSegmentBatch <= 0 {
		return fmt.Errorf("--segment-batch-size must be greater than 0, got: %d", deleteMirrorsSegmentBatch)
	}
	if deleteMirrorsSegmentBatch > 128 {
		return fmt.Errorf("--segment-batch-size must not exceed 128, got: %d", deleteMirrorsSegmentBatch)
	}
	if _, err := time.ParseDuration(deleteMirrorsTimeout); err != nil {
		return fmt.Errorf("--timeout must be a valid duration (e.g. 30m, 2h): %w", err)
	}
	return nil
}

// runDeleteMirrorsCmd is the main execution function for "gpctl delete mirrors".
func runDeleteMirrorsCmd(cmd *cobra.Command) error {
	if !IsConfigured {
		return fmt.Errorf("gpservice is not configured, run 'gpservice init' first then start it with 'gpservice start'")
	}
	// TODO: IsGpserviceRunning only checks if the Hub is reachable from this CLI instance.
	// It does not detect gpservice running on a different host or another user's session.
	if !IsGpserviceRunning {
		return fmt.Errorf("gpservice is not running, run 'gpservice start' first")
	}

	defer gplog.Info("Logs can be found at %s", gplog.GetLogFilePath())

	// --clean: dispatch CleanDeleteMirrors RPC for state-file-driven recovery.
	if deleteMirrorsClean {
		return runDeleteMirrorsClean()
	}

	gplog.Info("Using master data directory: %s, GPHOME: %s, PGPORT: %s",
		MasterDataDirectory, cmdGpHome, os.Getenv("PGPORT"))

	// Connect to coordinator to display mirror information to the user.
	// We use a fresh context here (before the signal handler is installed) so
	// that a Ctrl+C before confirmation simply terminates the process cleanly
	// without leaving the hub mutex locked. The signal handler is installed only
	// after the user confirms — from that point on Ctrl+C triggers the interrupt
	// prompt and rollback flow.
	conn, err := greenplum.GetCoordinatorConn(context.Background(), MasterDataDirectory, "", true)
	if err != nil {
		return fmt.Errorf("failed to connect to master: %w", err)
	}
	defer func() {
		if conn != nil && conn.DB != nil {
			conn.DB.Close()
		}
	}()

	gparray, err := greenplum.NewGpArrayFromCatalog(conn.DB)
	if err != nil {
		return fmt.Errorf("failed to load cluster configuration: %w", err)
	}

	if !gparray.HasMirrors() {
		return fmt.Errorf("cluster has no mirrors configured; nothing to delete")
	}

	mirrors := gparray.GetMirrorSegments()

	// Always display mirror information grouped by host before confirmation.
	printMirrorTable(mirrors)

	// Skip confirmation in --dry-run mode.
	if !deleteMirrorsDryRun {
		if !confirmDeleteMirrors(deleteMirrorsCatalogOnly) {
			gplog.Info("Aborted by user.")
			return nil
		}
	}

	// Install the signal handler AFTER the user confirms. A Ctrl+C before this
	// point uses default OS handling (clean exit). After confirmation, the handler
	// intercepts SIGINT to offer the interrupt prompt and drive rollback on the Hub.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ctrl := ui.NewStreamController()
	program.SetSignalHandler(ctrl, cancel)

	lockDir, err := program.NewLockDir(cmd)
	if err != nil {
		return err
	}
	defer func() {
		if removeErr := lockDir.Remove(); removeErr != nil {
			gplog.Error("failed to remove lock directory: %v", removeErr)
		}
	}()

	// Parse timeout flag into seconds.
	duration, _ := time.ParseDuration(deleteMirrorsTimeout)
	timeoutSeconds := int64(duration.Seconds())

	hubClient, err := gpservice_config.ConnectToHub(Conf)
	if err != nil {
		return fmt.Errorf("failed to connect to Hub service: %w", err)
	}

	stream, err := hubClient.DeleteMirrors(ctx, &idl.DeleteMirrorsRequest{
		Options: &idl.HubRequestOptions{
			DryRun:  deleteMirrorsDryRun,
			Verbose: verbose,
		},
		CoordinatorDataDir:      MasterDataDirectory,
		CatalogOnly:             deleteMirrorsCatalogOnly,
		SegmentBatchSize:        deleteMirrorsSegmentBatch,
		IgnoreBackupFiles:       deleteMirrorsIgnoreBackups,
		DirectoryTimeoutSeconds: timeoutSeconds,
	})
	if err != nil {
		return fmt.Errorf("failed to initiate delete mirrors: %w", err)
	}

	if err = ui.ParseStreamResponseFn(stream, ctrl); err != nil {
		if program.IsTerminationRequested() {
			stateFilepath, _ := greenplum.GetMirrorDeleteStateFilepath()
			stateFilePresent := isStateFilePresent(stateFilepath, 3*time.Second)
			if !stateFilePresent {
				gplog.Warn("Operation was interrupted. The cluster has been rolled back. You can safely re-run 'gpctl delete mirrors'.")
			} else if isCatalogUpdated(stateFilepath) {
				gplog.Warn("Operation was interrupted after catalog update. Run 'gpctl delete mirrors --clean' to complete cleanup.")
			} else {
				gplog.Warn("Operation was interrupted and rollback failed. Run 'gpctl delete mirrors --clean' to complete the rollback.")
			}
			return &program.ErrorUserTermination{}
		}
		return fmt.Errorf("delete mirrors failed: %w", err)
	}

	if program.IsTerminationRequested() {
		gplog.Warn("Termination was requested but delete mirrors had already completed")
	}

	if ctrl.HasPartialFailures() {
		gplog.Warn("Mirror removal completed with partial failures.")
		gplog.Warn("The following data directories could not be deleted and must be removed manually:")
		for _, detail := range ctrl.PartialFailureDetails() {
			gplog.Warn("  %s", detail)
		}
		return fmt.Errorf("mirror removal completed with partial failures: some data directories could not be deleted, remove them manually")
	}

	if !deleteMirrorsDryRun {
		gplog.Info("Mirror removal complete.")
		gplog.Info("To reclaim replication resources in mirrorless mode, set the following in postgresql.conf on the master and each segment:")
		gplog.Info("  wal_level=minimal")
		gplog.Info("  max_wal_senders=0")
		gplog.Info("  max_replication_slots=0")
		gplog.Info("  wal_keep_segments=0")
		gplog.Info("NOTE: gpconfig cannot modify these GUCs in Greenplum 6. Edit postgresql.conf directly for each segment, then restart with 'gpstop -ar'.")
		gplog.Info("NOTE: If a standby master is configured, keep wal_level=archive and do not change max_wal_senders or max_replication_slots.")
	}
	return nil
}

// runDeleteMirrorsClean dispatches CleanDeleteMirrors RPC.
func runDeleteMirrorsClean() error {
	stateFilepath, err := greenplum.GetMirrorDeleteStateFilepath()
	if err != nil {
		return fmt.Errorf("failed to get state file path: %w", err)
	}

	if _, statErr := utils.System.Stat(stateFilepath); os.IsNotExist(statErr) {
		gplog.Info(constants.MirrorDeleteCleanOutputMsg)
		return nil
	}

	gplog.Info("Found state file from previous delete mirrors operation.")

	// Read the state file locally to detect pre-catalog vs post-catalog.
	// Pre-catalog rollback is destructive (restarts mirrors, modifies pg_hba.conf)
	// and requires explicit user confirmation. Post-catalog is informational only.
	sm, smErr := program.NewStateManager(constants.GpctlDeleteMirrorsStateFile, false)
	if smErr == nil {
		defer func() {
			if closeErr := sm.Close(); closeErr != nil {
				gplog.Warn("failed to close state manager: %v", closeErr)
			}
		}()
		catalogUpdatedVal, _ := sm.Get("catalog_updated")
		if catalogUpdatedVal != "true" {
			gplog.Info("This will roll back the interrupted operation: stopped mirrors will be restarted and pg_hba.conf entries restored.")
			if !ui.AskUserYesOrNo("Proceed with rollback?") {
				gplog.Info("Rollback cancelled. State file retained.")
				return nil
			}
		}
	}

	client, err := gpservice_config.ConnectToHub(Conf)
	if err != nil {
		return fmt.Errorf("failed to connect to Hub service: %w", err)
	}

	reply, err := client.CleanDeleteMirrors(context.Background(), &idl.CleanDeleteMirrorsRequest{})
	if err != nil {
		if grpcStatus.Code(err) == codes.NotFound {
			gplog.Info(constants.MirrorDeleteCleanOutputMsg)
			return nil
		}
		return fmt.Errorf("clean delete mirrors failed: %w", err)
	}

	if reply != nil && reply.Message != "" {
		gplog.Info("%s", reply.Message)
	}
	return nil
}

// printMirrorTable displays the mirror segments grouped by host to the user.
// Output is written via gplog.Info so it appears in both console and log file.
func printMirrorTable(mirrors []greenplum.Segment) {
	// Group mirrors by hostname.
	byHost := make(map[string][]greenplum.Segment)
	for _, m := range mirrors {
		byHost[m.Hostname] = append(byHost[m.Hostname], m)
	}

	// Sort hosts for deterministic output.
	hosts := make([]string, 0, len(byHost))
	for h := range byHost {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)

	separator := strings.Repeat("-", 60)
	gplog.Info("")
	gplog.Info("Mirror segments to be REMOVED:")
	gplog.Info("%s", separator)
	for _, host := range hosts {
		segs := byHost[host]
		gplog.Info("[%s]: Count: %d", host, len(segs))
		for _, seg := range segs {
			gplog.Info("  %d:m:%s  (Content ID: %d, DBID: %d)",
				seg.Port, seg.DataDir, seg.Content, seg.Dbid)
		}
	}
	gplog.Info("%s", separator)
	gplog.Info("Total mirrors to be removed = %d", len(mirrors))
	gplog.Info("")
}

// isStateFilePresent polls until the state file is removed (hub rollback finished)
// or the timeout elapses. Returns true if the file still exists after the timeout,
// false if it was removed before the deadline.
func isStateFilePresent(path string, timeout time.Duration) bool {
	deadline := utils.System.CurrentTime().Add(timeout)
	for utils.System.CurrentTime().Before(deadline) {
		if _, err := utils.System.Stat(path); os.IsNotExist(err) {
			return false
		}
		utils.System.Sleep(200 * time.Millisecond)
	}
	_, err := utils.System.Stat(path)
	return err == nil
}

// isCatalogUpdated reads the catalog_updated flag from the state file using
// structured JSON parsing to avoid false positives from substring matching.
func isCatalogUpdated(path string) bool {
	data, err := utils.System.ReadFile(path)
	if err != nil {
		return false
	}
	var state struct {
		CatalogUpdated string `json:"catalog_updated"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return false
	}
	return state.CatalogUpdated == "true"
}

// confirmDeleteMirrors prints a destructive-action warning and prompts the user
// to confirm (y/n) before proceeding. Uses ui.AskUserYesOrNo which accepts "y"
// (case-insensitive) and enforces a timeout.
// When catalogOnly is true, data directories are retained on disk and the warning
// text reflects that.
func confirmDeleteMirrors(catalogOnly bool) bool {
	gplog.Info("WARNING: This operation is DESTRUCTIVE and IRREVERSIBLE.")
	gplog.Info("         All mirror segments will be permanently removed from the cluster.")
	if catalogOnly {
		gplog.Info("         Catalog entries and replication slots will be removed.")
		gplog.Info("         Data directories will be RETAINED on disk (--catalog-only).")
	} else {
		gplog.Info("         Mirror data directories and replication slots will be deleted.")
	}
	gplog.Info("         This operation CANNOT be undone.")
	return ui.AskUserYesOrNo("Are you sure you want to proceed?")
}
