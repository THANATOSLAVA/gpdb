package greenplum

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/postgres"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/dbconn"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

func GetPostgresGpVersion(gpHome string) (string, error) {
	pgGpVersionCmd := &postgres.Postgres{GpVersion: true}
	out, err := utils.RunGpCommand(pgGpVersionCmd, gpHome)
	if err != nil {
		return "", fmt.Errorf("fetching postgres gp-version: %w", err)
	}

	return strings.TrimSpace(out.String()), nil
}

func GetDefaultLogDir() (string, error) {
	gpBaseDir, err := utils.System.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get GPDB base directory: %w", err)
	}
	return filepath.Join(gpBaseDir, constants.GPDBDefaultLogDirPath), nil
}

// GetPostgresControlData runs pg_controldata for the given data directory and returns its output.
func GetPostgresControlData(dataDir string, gpHome string) (string, error) {
	pgControlDataCmd := &postgres.PgControlData{PgData: dataDir}
	out, err := utils.RunGpCommand(pgControlDataCmd, gpHome)
	if err != nil {
		return "", fmt.Errorf("fetching postgres control data: %w - %s", err, out.String())
	}
	return strings.TrimSpace(out.String()), nil
}

// GetPostgresCatalogVersion runs postgres --catalog-version and returns the catalog version string.
func GetPostgresCatalogVersion(gpHome string) (string, error) {
	pgGpVersionCmd := &postgres.Postgres{CatalogVersion: true}
	out, err := utils.RunGpCommand(pgGpVersionCmd, gpHome)
	if err != nil {
		return "", fmt.Errorf("fetching postgres catalog version: %w - %s", err, out.String())
	}

	// Sample output:
	//Catalog version number:               302307241

	parsedOut := strings.SplitN(strings.TrimSpace(out.String()), ":", 2)
	if len(parsedOut) != 2 {
		return "", fmt.Errorf("unexpected postgres catalog version output: %s", out.String())
	}
	return strings.TrimSpace(parsedOut[1]), nil
}

// GetDataDirectoryCatalogVersion returns the catalog version from pg_controldata for the given data directory.
func GetDataDirectoryCatalogVersion(dataDir string, gpHome string) (string, error) {
	pgControlData, err := GetPostgresControlData(dataDir, gpHome)
	if err != nil {
		return "", err
	}

	catalogVersion, err := GetValueFromControlData(&pgControlData, "Catalog version number")
	if err != nil {
		return "", err
	}

	return catalogVersion, nil
}

// GetTimeLineID returns the "Latest checkpoint's TimeLineID" from pg_controldata for the given data directory.
func GetTimeLineID(dataDir string, gpHome string) (string, error) {
	pgControlData, err := GetPostgresControlData(dataDir, gpHome)
	if err != nil {
		return "", err
	}

	timelineID, err := GetValueFromControlData(&pgControlData, "Latest checkpoint's TimeLineID")
	if err != nil {
		return "", err
	}

	return timelineID, nil
}

// ValidateCatalogVersion validates that the postgres catalog version matches the
// catalog version of the data directory (e.g. coordinator or segment).
func ValidateCatalogVersion(gpHome string, dataDir string) error {
	postGresCatalogVersion, err := GetPostgresCatalogVersion(gpHome)
	if err != nil {
		return err
	}

	dataDirCatalogVersion, err := GetDataDirectoryCatalogVersion(dataDir, gpHome)
	if err != nil {
		return fmt.Errorf("error getting catalog version: %w", err)
	}
	if postGresCatalogVersion != dataDirCatalogVersion {
		return fmt.Errorf("postgres catalog version: %s does not match directory catalog version: %s", postGresCatalogVersion, dataDirCatalogVersion)
	}
	return nil
}

// GetValueFromControlData parses pg_controldata-style output and returns the value for the given field name (e.g. "Catalog version number").
// pgControlData must be non-nil.
func GetValueFromControlData(pgControlData *string, fieldName string) (string, error) {
	if pgControlData == nil {
		return "", fmt.Errorf("pgControlData cannot be nil")
	}
	re := regexp.MustCompile(fmt.Sprintf("^%s:\\s+(.*)$", regexp.QuoteMeta(fieldName)))
	lines := strings.Split(*pgControlData, "\n")
	for _, line := range lines {
		match := re.FindStringSubmatch(line)
		if len(match) > 0 {
			return strings.TrimSpace(match[1]), nil
		}
	}
	return "", fmt.Errorf("no value found for %s", fieldName)
}

// GetCoordinatorConn creates a connection object for the coordinator segment
// given only its data directory. This function is expected to be called on the
// coordinator host only. By default it creates a non utility mode connection
// and uses the 'template1' database if no database is provided
func GetCoordinatorConn(ctx context.Context, datadir, dbname string, utility ...bool) (*utils.DBConnWithContext, error) {
	value, err := postgres.GetConfigValue(datadir, "port")
	if err != nil {
		return nil, err
	}

	port, err := strconv.Atoi(value)
	if err != nil {
		return nil, err
	}

	if dbname == "" {
		dbname = constants.DefaultDatabase
	}
	conn := utils.NewDBConnWithContext(ctx, dbname)
	conn.DB.Port = port

	err = conn.DB.Connect(1, utility...)
	if err != nil {
		return nil, err
	}

	return &conn, nil
}

func TriggerFtsProbe(coordinatorDataDir string) error {
	conn, err := GetCoordinatorConn(context.Background(), coordinatorDataDir, "")
	if err != nil {
		return err
	}
	defer conn.DB.Close()

	query := "SELECT gp_request_fts_probe_scan()"
	gplog.Debug("Executing query %q", query)
	_, err = conn.DB.Exec(query)
	if err != nil {
		return fmt.Errorf("triggering FTS probe: %w", err)
	}

	return nil
}

// GetFtsProbeTimeout computes the worst-case time FTS needs to declare a
// segment dead: gp_fts_probe_retries * gp_fts_probe_timeout.
// Falls back to 120 s (6 * 20) if the GUC query fails.
//
// gp_fts_probe_timeout has GUC_UNIT_S so current_setting() returns "20s" not "20".
// pg_settings.setting is always the bare integer, so we query it instead.
func GetFtsProbeTimeout(conn *utils.DBConnWithContext) time.Duration {
	type gucRow struct {
		Retries     int `db:"retries"`
		TimeoutSecs int `db:"timeout_secs"`
	}
	var row gucRow
	query := "SELECT " +
		"(SELECT setting::int FROM pg_settings WHERE name = 'gp_fts_probe_retries') AS retries, " +
		"(SELECT setting::int FROM pg_settings WHERE name = 'gp_fts_probe_timeout') AS timeout_secs"
	if err := conn.DB.Get(&row, query); err != nil {
		gplog.Warn("failed to read FTS probe GUCs, using 120s fallback: %v", err)
		return 120 * time.Second
	}
	return time.Duration(row.Retries*row.TimeoutSecs) * time.Second
}

// WaitForMirrorsDown polls gp_segment_configuration until all data-segment mirrors
// (content != -1) show status='d', or until timeout elapses. The standby coordinator
// (content=-1, role='m') is explicitly excluded because FTS never changes its status.
// The ctx parameter allows the caller to abort the wait early (e.g. on Ctrl+C).
func WaitForMirrorsDown(ctx context.Context, conn *utils.DBConnWithContext, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		count, err := dbconn.SelectInt(conn.DB,
			"SELECT count(*)::int FROM gp_segment_configuration WHERE role='m' AND status != 'd' AND content != -1")
		if err != nil {
			return fmt.Errorf("verifying mirrors marked down: %w", err)
		}
		if count == 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%d mirror(s) not yet marked down after %v; mirrors may have been stopped but FTS has not confirmed all down — run 'gprecoverseg' if needed, or re-run 'gpctl delete mirrors'", count, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func GetConfigDir() (string, error) {
	baseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(baseDir, constants.GPDBConfigDirName), nil
}

func GetBaseDir() (string, error) {
	var baseDir string
	var err error

	value, ok := os.LookupEnv(constants.GPDBBaseHomeEnv)
	if !ok {
		baseDir, err = utils.System.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get GPDB base directory: %w", err)
		}
	} else {
		baseDir = strings.TrimSpace(value)
		if value == "" {
			return "", fmt.Errorf("value for GREENPLUM_BASE_HOME environment variable cannot be empty")
		}
	}

	return filepath.Join(baseDir, fmt.Sprintf("greenplum-%d", constants.GPDBMajorVersion)), nil
}

func GetUtilsDir() (string, error) {
	gpBaseDir, err := GetBaseDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpBaseDir, constants.GPDBUtilsDirName), nil
}

func SetupBaseDir() error {
	errPrefix := "initialising GPDB base directory"

	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	err = os.MkdirAll(gpUtilsDir, 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	gpConfigDir, err := GetConfigDir()
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	err = os.MkdirAll(gpConfigDir, 0755)
	if err != nil {
		return fmt.Errorf("%s: %w", errPrefix, err)
	}

	return nil
}

func GetClusterCleanupFilepath() (string, error) {
	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpUtilsDir, constants.GpctlInitCleanupFile), nil
}

// BackoutMap represents SQL statements that can be used to revert segment configuration changes
type BackoutMap map[int][]string

// SegmentMove represents a single segment move operation
type SegmentMove struct {
	OldSegment *idl.Segment
	NewSegment *idl.Segment
}

// UpdateSegmentConfiguration updates the gp_segment_configuration table with new segment locations
// and returns a backout map that can be used to revert the changes if needed.
// This function follows the Python updateSystemConfig pattern from configurationImplGpdb.py
// It uses gp_remove_segment_mirror() and gp_add_segment() catalog functions
func UpdateSegmentConfiguration(segmentMoves []*SegmentMove, conn *utils.DBConnWithContext) (BackoutMap, error) {
	backoutMap := make(BackoutMap)

	if len(segmentMoves) == 0 {
		return backoutMap, nil
	}

	gplog.Debug("Starting segment configuration update transaction")

	// Begin transaction - following Python's pattern: dbconn.execSQL(conn, "BEGIN")
	_, err := conn.DB.ExecContext(conn.Ctx, "BEGIN")
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}

	// Use defer to automatically rollback on error if commit hasn't been called
	committed := false
	defer func() {
		if !committed {
			gplog.Debug("Rolling back transaction due to error")
			_, _ = conn.DB.ExecContext(conn.Ctx, "ROLLBACK")
		}
	}()

	// Enable system table modifications
	_, err = conn.DB.ExecContext(conn.Ctx, "SET allow_system_table_mods=true")
	if err != nil {
		return nil, fmt.Errorf("failed to enable system table modifications: %w", err)
	}

	// Process each segment move
	for _, move := range segmentMoves {
		oldSeg := move.OldSegment
		newSeg := move.NewSegment

		// First, get the current segment configuration details
		// We need: dbid, content, role, preferred_role, mode, status for proper catalog operations
		dbidQuery := fmt.Sprintf("SELECT dbid, content, role, preferred_role, mode, status, hostname, address, datadir, port FROM gp_segment_configuration WHERE hostname='%s' AND datadir='%s' AND port=%d",
			oldSeg.HostName, oldSeg.DataDirectory, oldSeg.Port)

		gplog.Debug("Executing query %q", dbidQuery)

		rows, err := conn.DB.Query(dbidQuery)
		if err != nil {
			return nil, fmt.Errorf("failed to query segment configuration for %s:%d:%s: %w",
				oldSeg.HostName, oldSeg.Port, oldSeg.DataDirectory, err)
		}

		if !rows.Next() {
			_ = rows.Close()
			return nil, fmt.Errorf("no segment found with hostname='%s', datadir='%s', port=%d",
				oldSeg.HostName, oldSeg.DataDirectory, oldSeg.Port)
		}

		var dbid, content int32
		var role, preferredRole, mode, status string
		var currentHostname, currentAddress, currentDatadir string
		var currentPort int32
		err = rows.Scan(&dbid, &content, &role, &preferredRole, &mode, &status, &currentHostname, &currentAddress, &currentDatadir, &currentPort)
		gplog.Debug("Scanned segment configuration: dbid=%d, content=%d, role=%s, preferred_role=%s, mode=%s, status=%s, hostname=%s, address=%s, datadir=%s, port=%d",
			dbid, content, role, preferredRole, mode, status, currentHostname, currentAddress, currentDatadir, currentPort)
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to scan segment configuration for %s:%d:%s: %w",
				oldSeg.HostName, oldSeg.Port, oldSeg.DataDirectory, err)
		}

		// Step 1: Remove the mirror segment using gp_remove_segment_mirror()
		// Following Python's __callSegmentRemoveMirror pattern
		removeSQL := fmt.Sprintf("SELECT gp_remove_segment_mirror(%d::int2)", content)
		gplog.Debug("Removing mirror segment: %s", removeSQL)

		removeRows, err := conn.DB.Query(removeSQL)
		if err != nil {
			return nil, fmt.Errorf("failed to remove mirror segment for content %d: %w", content, err)
		}

		var removeResult bool
		if removeRows.Next() {
			err = removeRows.Scan(&removeResult)
			_ = removeRows.Close()
			if err != nil || !removeResult {
				return nil, fmt.Errorf("gp_remove_segment_mirror returned false for content %d", content)
			}
		} else {
			_ = removeRows.Close()
			return nil, fmt.Errorf("gp_remove_segment_mirror returned no rows for content %d", content)
		}

		// Step 2: Add the segment back with new location using gp_add_segment()
		// Following Python's __getSegmentAddMirrorSQL pattern
		// gp_add_segment(dbid, content, role, preferred_role, mode, status, port, hostname, address, datadir)
		addSQL := fmt.Sprintf("SELECT gp_add_segment(%d::int2, %d::int2, 'm', '%s', 'n', 'd', %d, '%s', '%s', '%s')",
			dbid, content, preferredRole, newSeg.Port, newSeg.HostName, newSeg.HostAddress, newSeg.DataDirectory)
		gplog.Debug("Adding mirror segment with new location: %s", addSQL)

		addRows, err := conn.DB.Query(addSQL)
		if err != nil {
			return nil, fmt.Errorf("failed to add mirror segment for content %d: %w", content, err)
		}

		var returnedDbid int32
		if addRows.Next() {
			err = addRows.Scan(&returnedDbid)
			_ = addRows.Close()
			if err != nil {
				return nil, fmt.Errorf("failed to scan returned dbid for content %d: %w", content, err)
			}
			if returnedDbid != dbid {
				gplog.Warn("Expected dbid %d but got %d from gp_add_segment", dbid, returnedDbid)
			}
		} else {
			_ = addRows.Close()
			return nil, fmt.Errorf("gp_add_segment returned no rows for content %d", content)
		}

		// Create backout statements to restore original configuration
		// Following Python's backout pattern: remove new segment and add back old segment
		backoutRemoveSQL := fmt.Sprintf("SELECT gp_remove_segment_mirror(%d::int2)", content)
		backoutMap[int(dbid)] = append(backoutMap[int(dbid)], backoutRemoveSQL)

		// Backout: add segment with original location
		backoutAddSQL := fmt.Sprintf("SELECT gp_add_segment(%d::int2, %d::int2, 'm', '%s', 'n', 'd', %d, '%s', '%s', '%s')",
			dbid, content, preferredRole, currentPort, currentHostname, currentAddress, currentDatadir)
		backoutMap[int(dbid)] = append(backoutMap[int(dbid)], backoutAddSQL)

		// Add configuration history for backout
		backoutHistoryStmt := fmt.Sprintf(
			"INSERT INTO gp_configuration_history (time, dbid, \"description\") VALUES(now(), %d, 'gpmovesegments: segment config for backout: reverted segment configuration for dbid %d')",
			dbid, dbid)
		backoutMap[int(dbid)] = append(backoutMap[int(dbid)], backoutHistoryStmt)

		// Insert configuration history entry - following Python's __insertConfigHistory
		historyQuery := fmt.Sprintf(
			"INSERT INTO gp_configuration_history (time, dbid, \"description\") VALUES(now(), %d, 'gpmovesegments: moved segment from %s:%d:%s to %s:%d:%s')",
			dbid, currentHostname, currentPort, currentDatadir, newSeg.HostName, newSeg.Port, newSeg.DataDirectory)

		_, err = conn.DB.ExecContext(conn.Ctx, historyQuery)
		if err != nil {
			return nil, fmt.Errorf("failed to insert configuration history for dbid %d: %w", dbid, err)
		}

		gplog.Debug("Moved segment configuration: dbid=%d, content=%d, old_location=%s:%d:%s, new_location=%s:%d:%s",
			dbid, content, oldSeg.HostName, oldSeg.Port, oldSeg.DataDirectory,
			newSeg.HostName, newSeg.Port, newSeg.DataDirectory)
	}

	// Commit transaction - following Python's pattern: dbconn.execSQL(conn, "COMMIT")
	gplog.Debug("Committing configuration table changes")
	_, err = conn.DB.ExecContext(conn.Ctx, "COMMIT")
	if err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Mark as committed so defer won't rollback
	committed = true
	gplog.Info("Successfully updated segment configuration for %d segments", len(segmentMoves))
	return backoutMap, nil
}

// RevertSegmentConfiguration reverts segment configuration changes using the provided backout map.
// This function follows the Python pattern with transaction management
// It executes the backout SQL which uses gp_remove_segment_mirror() and gp_add_segment()
func RevertSegmentConfiguration(backoutMap *BackoutMap, conn *utils.DBConnWithContext, mirrorsFailedToCreate *[]int32) error {
	if len(*backoutMap) == 0 {
		gplog.Debug("No segment configuration changes to revert")
		return nil
	}

	gplog.Info("Reverting segment configuration changes for dbids: %v", *mirrorsFailedToCreate)

	// Begin transaction for backout operations
	_, err := conn.DB.ExecContext(conn.Ctx, "BEGIN")
	if err != nil {
		return fmt.Errorf("failed to begin transaction for revert: %w", err)
	}

	// Use defer to automatically rollback on error if commit hasn't been called
	committed := false
	defer func() {
		if !committed {
			gplog.Debug("Rolling back revert transaction due to error")
			_, _ = conn.DB.ExecContext(conn.Ctx, "ROLLBACK")
		}
	}()

	// Enable system table modifications
	_, err = conn.DB.ExecContext(conn.Ctx, "SET allow_system_table_mods=true")
	if err != nil {
		return fmt.Errorf("failed to enable system table modifications for revert: %w", err)
	}

	// Execute all backout statements for failed segments
	for _, dbid := range *mirrorsFailedToCreate {
		statements := (*backoutMap)[int(dbid)]
		gplog.Debug("Executing %d backout statements for dbid %d", len(statements), dbid)

		for i, stmt := range statements {
			gplog.Debug("Executing backout statement %d for dbid %d: %s", i+1, dbid, stmt)

			// The backout statements are SELECT queries (gp_remove_segment_mirror, gp_add_segment)
			// or INSERT statements (configuration history)
			if strings.HasPrefix(strings.TrimSpace(stmt), "SELECT") {
				rows, err := conn.DB.Query(stmt)
				if err != nil {
					return fmt.Errorf("failed to execute backout query for dbid %d: %s, error: %w", dbid, stmt, err)
				}
				// For SELECT statements, we need to consume the result
				if rows.Next() {
					var result interface{}
					_ = rows.Scan(&result)
					gplog.Debug("Backout query result for dbid %d: %v", dbid, result)
				}
				_ = rows.Close()
			} else {
				// For INSERT statements (configuration history)
				_, err := conn.DB.ExecContext(conn.Ctx, stmt)
				if err != nil {
					return fmt.Errorf("failed to execute backout statement for dbid %d: %s, error: %w", dbid, stmt, err)
				}
			}
		}
	}

	// Commit the backout transaction
	gplog.Debug("Committing backout configuration changes")
	_, err = conn.DB.ExecContext(conn.Ctx, "COMMIT")
	if err != nil {
		return fmt.Errorf("failed to commit backout transaction: %w", err)
	}

	// Mark as committed so defer won't rollback
	committed = true
	gplog.Info("Successfully reverted segment configuration changes for dbids: %v", *mirrorsFailedToCreate)
	return nil
}

// getTableSpaceLocations gets tablespace locations for a specific mirror data directory
// This is equivalent to the Python get_tablespace_locations function
func GetTableSpaceLocations(mirrorDataDirectory string, conn *utils.DBConnWithContext) (map[string][]string, []string, error) {
	// Connect to the database

	// SQL query to get tablespace locations for a specific mirror data directory
	// This matches the Python implementation for the non-all_hosts case
	tablespaceLocationSQL := `
		SELECT c.hostname, t.tblspc_loc||'/'||c.dbid as tblspc_loc
		FROM (
			SELECT *
			FROM (
				SELECT oid FROM pg_tablespace
				WHERE spcname NOT IN ('pg_default', 'pg_global')
			) AS _q1,
			LATERAL gp_tablespace_location(_q1.oid)
		) AS t
		JOIN gp_segment_configuration AS c
		ON t.gp_segment_id = c.content
		AND c.datadir = $1`

	rows, err := conn.DB.QueryWithArgs(tablespaceLocationSQL, mirrorDataDirectory)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to query tablespace locations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	tablespaceLocations := make(map[string][]string)
	tablespaces := []string{}

	for rows.Next() {
		var hostname, tblspcLoc string
		if err := rows.Scan(&hostname, &tblspcLoc); err != nil {
			return nil, nil, fmt.Errorf("failed to scan tablespace location row: %w", err)
		}

		// Store the tablespace location for this hostname
		tablespaceLocations[hostname] = append(tablespaceLocations[hostname], tblspcLoc)
		tablespaces = append(tablespaces, tblspcLoc)

		gplog.Debug("Found tablespace location: hostname=%s, location=%s",
			hostname, tblspcLoc)
	}

	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("error iterating tablespace location rows: %w", err)
	}

	gplog.Debug("Found %d tablespace locations for mirror data directory: %s",
		len(tablespaces), mirrorDataDirectory)

	return tablespaceLocations, tablespaces, nil
}

// GetHostnamesFromHosts takes a list of hosts, performs SSH to them in parallel, and runs the hostname command
// returns list of hostname
func GetHostnamesFromHosts(hosts []string) ([]string, error) {
	var hostnames []string

	res, err := remote.ExecuteRemoteCmd(hosts, "hostname")
	if err != nil {
		return hostnames, err
	}

	for _, out := range res {
		if !slices.Contains(hostnames, out) {
			hostnames = append(hostnames, out)
		}
	}

	return hostnames, err
}

func GetMirrorCleanupFilepath() (string, error) {
	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpUtilsDir, constants.GpctlInitMirrorsCleanupFile), nil
}

// GetAllMirrorTablespaceDirs queries tablespace locations for all provided mirror data
// directories in a single SQL round-trip. It returns a map from dbid to the list of
// tablespace directory paths on that segment's host.
//
// Must be called over a non-utility (dispatcher) coordinator connection because
// gp_tablespace_location() cannot execute over a utility-mode connection.
func GetAllMirrorTablespaceDirs(mirrors []Segment, conn *utils.DBConnWithContext) (map[int32][]string, error) {
	result := make(map[int32][]string, len(mirrors))
	if len(mirrors) == 0 {
		return result, nil
	}

	const tablespaceLocationSQL = `
		SELECT c.dbid, t.tblspc_loc || '/' || c.dbid AS tblspc_loc
		FROM (
			SELECT *
			FROM (
				SELECT oid FROM pg_tablespace
				WHERE spcname NOT IN ('pg_default', 'pg_global')
			) AS _q1,
			LATERAL gp_tablespace_location(_q1.oid)
		) AS t
		JOIN gp_segment_configuration AS c
		ON t.gp_segment_id = c.content
		WHERE c.role = 'm'`

	rows, err := conn.DB.QueryContext(conn.Ctx, tablespaceLocationSQL)
	if err != nil {
		return nil, fmt.Errorf("failed to query tablespace locations for mirrors: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var dbid int32
		var tblspcLoc string
		if err := rows.Scan(&dbid, &tblspcLoc); err != nil {
			return nil, fmt.Errorf("failed to scan tablespace location row: %w", err)
		}
		result[dbid] = append(result[dbid], tblspcLoc)
		gplog.Debug("Found tablespace location: dbid=%d, location=%s", dbid, tblspcLoc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tablespace location rows: %w", err)
	}

	gplog.Debug("Found tablespace locations for %d mirror dbids", len(result))
	return result, nil
}

// GetMirrorDeleteStateFilepath returns the path for the gpctl_delete_mirrors state file.
// The state file is created by StateManager with a "_state.json" suffix, matching the
// path produced by program.NewStateManager(constants.GpctlDeleteMirrorsStateFile, ...).
func GetMirrorDeleteStateFilepath() (string, error) {
	gpUtilsDir, err := GetUtilsDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(gpUtilsDir, constants.GpctlDeleteMirrorsStateFile+"_state.json"), nil
}

// DeregisterAllMirrors removes every mirror segment from gp_segment_configuration
// inside a single atomic transaction using gp_remove_segment_mirror().
// Once committed, the catalog no longer contains mirror entries.
func DeregisterAllMirrors(mirrors []Segment, conn *utils.DBConnWithContext) error {
	if len(mirrors) == 0 {
		return nil
	}

	gplog.Info("Removing %d mirror entries from catalog", len(mirrors))

	if _, err := conn.DB.ExecContext(conn.Ctx, "BEGIN"); err != nil {
		return fmt.Errorf("beginning mirror deregistration transaction: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			gplog.Debug("Rolling back mirror deregistration transaction")
			_, _ = conn.DB.ExecContext(conn.Ctx, "ROLLBACK")
		}
	}()

	for _, seg := range mirrors {
		query := fmt.Sprintf("SELECT pg_catalog.gp_remove_segment_mirror(%d::int2)", seg.Content)
		if _, err := conn.DB.ExecContext(conn.Ctx, query); err != nil {
			return fmt.Errorf("removing mirror for content %d (dbid %d): %w", seg.Content, seg.Dbid, err)
		}
		gplog.Debug("Deregistered mirror: content=%d dbid=%d", seg.Content, seg.Dbid)
	}

	if _, err := conn.DB.ExecContext(conn.Ctx, "COMMIT"); err != nil {
		return fmt.Errorf("committing mirror deregistration transaction: %w", err)
	}
	committed = true

	gplog.Info("Successfully removed %d mirror catalog entries", len(mirrors))
	return nil
}

// DropAllMirrorReplicationSlots drops the internal_wal_replication_slot on every
// primary segment. The SQL uses gp_dist_random which dispatches to each primary,
// so it requires a dispatcher (non-utility) coordinator connection. A dedicated
// non-utility connection is opened internally for this reason — the main hub
// connection is always utility-mode and cannot dispatch gp_dist_random queries.
// Non-existent slots are silently ignored (filtered by the WHERE clause).
func DropAllMirrorReplicationSlots(coordinatorDataDir string) error {
	if coordinatorDataDir == "" {
		coordinatorDataDir = os.Getenv("MASTER_DATA_DIRECTORY")
	}

	gplog.Info("Dropping mirror replication slots on primary segments")

	conn, err := GetCoordinatorConn(context.Background(), coordinatorDataDir, constants.DefaultDatabase)
	if err != nil {
		return fmt.Errorf("connecting to coordinator for slot drop: %w", err)
	}
	defer conn.DB.Close()

	query := fmt.Sprintf(`
		SELECT pg_catalog.pg_drop_replication_slot('%s')
		FROM gp_dist_random('pg_catalog.pg_replication_slots')
		WHERE slot_name = '%s'`, constants.ReplicationSlotName, constants.ReplicationSlotName)

	if _, err := conn.DB.ExecContext(conn.Ctx, query); err != nil {
		return fmt.Errorf("dropping replication slots: %w", err)
	}

	gplog.Info("Successfully dropped mirror replication slots")
	return nil
}
