// Package gpctl_delete_mirrors contains end-to-end integration tests for the
// "gpctl delete mirrors" command.
//
// Test file layout:
//
//	gpctl_delete_mirrors_suite_test.go   – TestMain, shared helpers and cluster lifecycle
//	gpctl_delete_mirrors_test.go         – happy-path and end-to-end tests
//	gpctl_delete_mirrors_cleanup_test.go – --clean flag behaviour
//	gpctl_delete_mirrors_dryrun_test.go  – --dry-run flag behaviour
//	gpctl_delete_mirrors_scenarios_test.go – backup, catalog-only, tablespace, slot tests
//
// # Prerequisites
//
// A GPDB 6X cluster with mirrors must already be running before executing
// these tests (GPDB_INITIALIZE=true in CI). The cluster topology is read from
// MASTER_DATA_DIRECTORY and PGPORT environment variables, which are exported by
// run_integration_tests.sh via ~/env.sh.
//
// After each test that deletes mirrors, restoreMirrors(t) re-adds mirrors via
// gpaddmirrors so the cluster is ready for the next test.
package gpctl_delete_mirrors

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

// ---------------------------------------------------------------------------
// Package-level flags / state
// ---------------------------------------------------------------------------

var (
	hostList           []string
	hostfile           = flag.String("hostfile", "", "file containing list of segment hosts (one per line)")
	coordinatorDatadir string
)

// Mirror data directory base used by the DinD CI cluster (matches MIRROR_DATA_DIRECTORY in clusterConfigFile).
const mirrorDataDirBase = "/data/gpdata/mirror"

// ---------------------------------------------------------------------------
// TestMain
// ---------------------------------------------------------------------------

func TestMain(m *testing.M) {
	flag.Parse()

	if *hostfile == "" {
		f, err := os.CreateTemp("", "hostfile")
		if err != nil {
			fmt.Printf("could not create temp hostfile: %v\n", err)
			os.Exit(1)
		}
		hostname, err := os.Hostname()
		if err != nil {
			fmt.Printf("could not get hostname: %v\n", err)
			os.Exit(1)
		}
		if err = os.WriteFile(f.Name(), []byte(hostname), 0o644); err != nil {
			fmt.Printf("could not write temp hostfile: %v\n", err)
			os.Exit(1)
		}
		*hostfile = f.Name()
	}

	// Read coordinator data directory from env (set by CI via ~/env.sh).
	// Fall back to the DinD cluster default when running locally.
	coordinatorDatadir = os.Getenv("MASTER_DATA_DIRECTORY")
	if coordinatorDatadir == "" {
		coordinatorDatadir = "/data/gpdata/coordinator/gpseg-1"
	}

	// Ensure PGPORT is set. Fall back to DinD cluster default (5432).
	if os.Getenv("PGPORT") == "" {
		//nolint:errcheck
		os.Setenv("PGPORT", "5432")
	}

	hostList = testutils.GetHostListFromFile(*hostfile)
	if len(hostList) == 0 {
		fmt.Printf("no hosts found in hostfile %q\n", *hostfile)
		os.Exit(1)
	}

	// Clean any stale gpservice / state-file leftovers from a previous run.
	// Do NOT stop the GPDB cluster — it is pre-initialized by the CI task.
	_, _ = testutils.RunGpserviceStop()
	testutils.RunGpServiceDelete() //nolint

	if clusterFile, err := greenplum.GetClusterCleanupFilepath(); err == nil {
		_ = os.Remove(clusterFile)
	}
	if mirrorFile, err := greenplum.GetMirrorCleanupFilepath(); err == nil {
		_ = os.Remove(mirrorFile)
	}
	if stateFile, err := greenplum.GetMirrorDeleteStateFilepath(); err == nil {
		_ = os.Remove(stateFile)
	}

	if err := testutils.ConfigureAndStartServices(*hostfile); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	//nolint:errcheck
	os.Setenv("MASTER_DATA_DIRECTORY", coordinatorDatadir)

	exitCode := m.Run()
	testutils.RunGpServiceDelete() //nolint

	os.Exit(exitCode)
}

// ---------------------------------------------------------------------------
// Mirror lifecycle helpers
// ---------------------------------------------------------------------------

// restoreMirrors adds mirrors back to the cluster using gpaddmirrors.
// Stale data directories are cleaned up inside writeGpAddMirrorsCfg before
// gpaddmirrors runs, so gpaddmirrors always starts with a clean slate.
// It is registered as a t.Cleanup function by every test that removes mirrors.
func restoreMirrors(t *testing.T) {
	t.Helper()
	addMirrors(t)
}

// addMirrors adds mirrors to the cluster via gpaddmirrors. A catalog check is
// performed first: if mirrors are already present the function returns without
// touching any data directories or running gpaddmirrors, preventing accidental
// removal of active primary data directories in an unbalanced cluster state.
func addMirrors(t *testing.T) {
	t.Helper()

	// Pre-check: skip gpaddmirrors entirely if mirrors already exist in the catalog.
	out, err := runPsqlSQL(
		"SELECT count(*) FROM gp_segment_configuration WHERE role='m' AND content >= 0;",
	)
	if err == nil {
		for _, row := range parsePsqlRows(out) {
			if len(row) >= 1 && row[0] != "0" {
				t.Logf("mirrors already present in catalog (%s mirrors), skipping gpaddmirrors", row[0])
				return
			}
		}
	}

	cfgFile := writeGpAddMirrorsCfg(t)
	result, gpaddErr := testutils.RunGpAddMirrors("-i", cfgFile)
	if gpaddErr != nil {
		t.Fatalf("gpaddmirrors failed: %v\noutput: %s", gpaddErr, result.OutputMsg)
	}
}

// writeGpAddMirrorsCfg writes a gpaddmirrors input file by querying the actual
// primary segments from the catalog. Format per line: contentId|host|host|port|datadir.
// Mirror ports are derived from preferred-primary ports (preferredPrimaryPort + 1000),
// matching the MIRROR_PORT_BASE offset used when the CI cluster was created with
// gpinitsystem. preferred_role is used (instead of role) so that port numbers remain
// stable even when the cluster is unbalanced after a failover.
// Any stale mirror data directories are removed so gpaddmirrors can initialise
// fresh mirrors regardless of whether the previous deletion was full or catalog-only.
func writeGpAddMirrorsCfg(t *testing.T) string {
	t.Helper()

	// Query content, hostname and port using preferred_role so the values are
	// stable regardless of whether the cluster is currently balanced or not.
	out, err := runPsqlSQL(
		"SELECT content, hostname, port FROM gp_segment_configuration WHERE preferred_role='p' AND content >= 0 ORDER BY content;",
	)
	if err != nil {
		t.Fatalf("could not query primary segments for gpaddmirrors config: %v\noutput: %s", err, out)
	}

	rows := parsePsqlRows(out)
	if len(rows) == 0 {
		t.Fatalf("no primary segments found in catalog")
	}

	cfgFile := testutils.GetTempFile(t, "gpaddmirrors.cfg")
	var lines []string
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		content := row[0]
		host := row[1]
		primaryPort, parseErr := strconv.Atoi(row[2])
		if parseErr != nil {
			t.Fatalf("invalid primary port %q: %v", row[2], parseErr)
		}
		mirrorPort := primaryPort + 1000
		dir := mirrorDirForContent(content)
		// Remove any stale data directory left over from a previous catalog-only
		// deletion so that gpaddmirrors always initialises a clean mirror.
		if rmErr := rmdirOnHost(host, dir); rmErr != nil {
			t.Logf("could not remove stale mirror dir %s on %s: %v", dir, host, rmErr)
		}
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%d|%s", content, host, host, mirrorPort, dir))
	}

	if err := os.WriteFile(cfgFile, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("failed to write gpaddmirrors config: %v", err)
	}
	return cfgFile
}

// mirrorDirForContent returns the mirror data directory for the given content ID.
// The path matches MIRROR_DATA_DIRECTORY from the CI cluster's gpinitsystem config.
func mirrorDirForContent(content string) string {
	return fmt.Sprintf("%s/gpseg%s", mirrorDataDirBase, content)
}

// ---------------------------------------------------------------------------
// Standby coordinator helper
// ---------------------------------------------------------------------------

// addStandbyCoordinator initializes a standby coordinator on the first host
// in hostList and registers cleanup to remove it. The test is skipped if
// gpinitstandby fails (e.g. because the feature is unavailable).
func addStandbyCoordinator(t *testing.T) {
	t.Helper()

	standbyDir := "/tmp/standby"
	standbyHost := hostList[0]

	_ = rmdirOnHost(standbyHost, standbyDir)

	out, err := exec.Command("gpinitstandby", "-a",
		"-s", standbyHost,
		"-S", standbyDir,
		"-P", "7001",
	).CombinedOutput()
	if err != nil {
		t.Logf("gpinitstandby output: %s", out)
		t.Skipf("could not initialize standby coordinator (skipping standby test): %v", err)
		return
	}
	t.Logf("standby master initialized: %s", out)

	t.Cleanup(func() {
		_, _ = exec.Command("gpactivatestandby", "-a", "-d", standbyDir).CombinedOutput()
		_ = rmdirOnHost(standbyHost, standbyDir)
	})
}

// ---------------------------------------------------------------------------
// Shared SQL / SSH helpers (used across multiple test files in this package)
// ---------------------------------------------------------------------------

// runPsqlSQL executes a SQL statement against the coordinator using psql.
func runPsqlSQL(sql string) (string, error) {
	out, err := exec.Command("psql", "-c", sql, "postgres").CombinedOutput()
	return string(out), err
}

// parsePsqlRows splits the plain-text output produced by "psql -c" into data rows,
// skipping the column-header line, the dashes separator, and the "(N rows)" footer.
func parsePsqlRows(out string) [][]string {
	var rows [][]string
	headerSeen := false
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "-") {
			headerSeen = true
			continue
		}
		if strings.HasPrefix(line, "(") {
			continue
		}
		if !headerSeen {
			continue
		}
		parts := strings.Split(line, "|")
		trimmed := make([]string, len(parts))
		for i, p := range parts {
			trimmed[i] = strings.TrimSpace(p)
		}
		rows = append(rows, trimmed)
	}
	return rows
}

// mkdirOnHost creates a directory on the given host.
func mkdirOnHost(host, dir string) error {
	localHostname, _ := os.Hostname()
	if host == localHostname || host == "localhost" || host == "127.0.0.1" {
		return os.MkdirAll(dir, 0o755)
	}
	out, err := exec.Command("ssh", host, "mkdir", "-p", dir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ssh mkdir -p %s on %s: %v\n%s", dir, host, err, out)
	}
	return nil
}

// rmdirOnHost removes a directory on the given host.
func rmdirOnHost(host, dir string) error {
	localHostname, _ := os.Hostname()
	if host == localHostname || host == "localhost" || host == "127.0.0.1" {
		return os.RemoveAll(dir)
	}
	out, err := exec.Command("ssh", host, "rm", "-rf", dir).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ssh rm -rf %s on %s: %v\n%s", dir, host, err, out)
	}
	return nil
}

// dirExistsOnHost reports whether the given directory exists on the host.
func dirExistsOnHost(host, dir string) (bool, error) {
	localHostname, _ := os.Hostname()
	if host == localHostname || host == "localhost" || host == "127.0.0.1" {
		_, err := os.Stat(dir)
		if os.IsNotExist(err) {
			return false, nil
		}
		return err == nil, err
	}
	out, err := exec.Command("ssh", host, fmt.Sprintf("test -d %s && echo yes || echo no", dir)).CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("ssh test -d %s on %s: %v\n%s", dir, host, err, out)
	}
	return strings.TrimSpace(string(out)) == "yes", nil
}

// writeStateFile writes a JSON-encoded state map to stateFilePath.
func writeStateFile(t *testing.T, stateFilePath string, state map[string]string) {
	t.Helper()
	data, err := json.MarshalIndent(state, "", "\t")
	if err != nil {
		t.Fatalf("could not marshal state data: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(stateFilePath), 0o755); err != nil {
		t.Fatalf("could not create state directory: %v", err)
	}
	if err := os.WriteFile(stateFilePath, data, 0o644); err != nil {
		t.Fatalf("could not write state file: %v", err)
	}
}

// firstMirrorHostAndDatadir queries the catalog for the first mirror segment.
func firstMirrorHostAndDatadir() (host, datadir string, err error) {
	out, err := runPsqlSQL(
		"SELECT hostname, datadir FROM gp_segment_configuration WHERE role='m' ORDER BY content LIMIT 1;",
	)
	if err != nil {
		return "", "", fmt.Errorf("psql failed: %w\noutput: %s", err, out)
	}
	for _, row := range parsePsqlRows(out) {
		if len(row) >= 2 {
			return row[0], row[1], nil
		}
	}
	return "", "", fmt.Errorf("no mirror rows found in psql output: %s", out)
}

// stopOnePrimary stops the first primary segment and registers cleanup to restart it.
// Cleanup runs gpstart, gprecoverseg, gprecoverseg -r (rebalance), then waits for
// the cluster to be fully balanced so subsequent tests always start clean.
func stopOnePrimary(t *testing.T) (host, datadir string) {
	t.Helper()

	out, err := runPsqlSQL(
		"SELECT hostname, datadir FROM gp_segment_configuration WHERE role='p' AND content >= 0 ORDER BY content LIMIT 1;",
	)
	if err != nil {
		t.Skipf("could not query primary segment info: %v", err)
	}

	for _, row := range parsePsqlRows(out) {
		if len(row) >= 2 {
			host, datadir = row[0], row[1]
			break
		}
	}
	if host == "" || datadir == "" {
		t.Skip("could not parse primary segment info — skipping")
	}

	if stopErr := testutils.RunGpStopSegment(datadir, host); stopErr != nil {
		t.Skipf("could not stop primary segment (skipping): %v", stopErr)
	}

	t.Cleanup(func() {
		_, _ = testutils.RunGpStart()
		_, _ = testutils.RunGpRecoverSeg()     // gprecoverseg -a
		_, _ = testutils.RunGpRecoverSeg("-r") // gprecoverseg -ar (rebalance)
		waitForClusterBalanced(t, 2*time.Minute)
	})

	return host, datadir
}

// waitForClusterBalanced polls gp_segment_configuration until every content
// segment is up (status='u') and running in its preferred role. It returns as
// soon as the cluster is balanced, or logs a warning after timeout.
func waitForClusterBalanced(t *testing.T, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := runPsqlSQL(
			"SELECT count(*) FROM gp_segment_configuration WHERE content >= 0 AND (status != 'u' OR role != preferred_role);",
		)
		if err == nil {
			rows := parsePsqlRows(out)
			if len(rows) > 0 && rows[0][0] == "0" {
				return
			}
		}
		time.Sleep(5 * time.Second)
	}
	t.Logf("timed out waiting for cluster to be balanced after %s", timeout)
}

// queryMirrorsFromCatalog returns all mirror segments from gp_segment_configuration.
func queryMirrorsFromCatalog() ([]greenplum.Segment, error) {
	out, err := runPsqlSQL(
		"SELECT dbid, content, role, preferred_role, mode, status, port, hostname, address, datadir FROM gp_segment_configuration WHERE role='m' ORDER BY content;",
	)
	if err != nil {
		return nil, fmt.Errorf("psql failed: %w\noutput: %s", err, out)
	}
	var segs []greenplum.Segment
	for _, row := range parsePsqlRows(out) {
		if len(row) < 10 {
			continue
		}
		var seg greenplum.Segment
		dbid, err := strconv.Atoi(row[0])
		if err != nil {
			return nil, fmt.Errorf("parsing dbid %q: %w", row[0], err)
		}
		content, err := strconv.Atoi(row[1])
		if err != nil {
			return nil, fmt.Errorf("parsing content %q: %w", row[1], err)
		}
		port, err := strconv.Atoi(row[6])
		if err != nil {
			return nil, fmt.Errorf("parsing port %q: %w", row[6], err)
		}
		seg.Dbid = dbid
		seg.Content = content
		seg.Role = row[2]
		seg.PreferredRole = row[3]
		seg.Mode = row[4]
		seg.Status = row[5]
		seg.Port = port
		seg.Hostname = row[7]
		seg.Address = row[8]
		seg.DataDir = row[9]
		segs = append(segs, seg)
	}
	return segs, nil
}

// allClusterHosts queries gp_segment_configuration for all distinct hostnames
// (coordinator + all segment hosts).
func allClusterHosts() ([]string, error) {
	out, err := runPsqlSQL(
		"SELECT DISTINCT hostname FROM gp_segment_configuration ORDER BY hostname;",
	)
	if err != nil {
		return nil, fmt.Errorf("could not query cluster hosts: %w\noutput: %s", err, out)
	}
	var hosts []string
	for _, row := range parsePsqlRows(out) {
		if len(row) >= 1 && row[0] != "" {
			hosts = append(hosts, row[0])
		}
	}
	return hosts, nil
}
