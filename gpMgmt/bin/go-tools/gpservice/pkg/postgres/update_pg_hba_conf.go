package postgres

import (
	"bufio"
	"fmt"
	"net"
	"path/filepath"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

const pgHbaConfFile = "pg_hba.conf"

func BuildCoordinatorPgHbaConf(pgdata string, addrs []string) error {
	pgHbaFilePath := filepath.Join(pgdata, pgHbaConfFile)

	file, err := utils.System.Open(pgHbaFilePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	updatedLines := []string{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "#") {
			updatedLines = append(updatedLines, line)
		}
	}

	user, err := utils.System.CurrentUser()
	if err != nil {
		return err
	}

	localAccessString := "local\t%s\t%s\tident"

	// Add local access entries
	line := fmt.Sprintf(localAccessString, "all", user.Username)
	updatedLines = append(updatedLines, line)
	line = fmt.Sprintf(localAccessString, "replication", user.Username)
	updatedLines = append(updatedLines, line)

	// Add samehost replication entry
	entries := createPgHbaEntries([]string{}, user.Username, true)
	updatedLines = append(updatedLines, entries...)

	entries = createPgHbaEntries(append([]string{"localhost"}, addrs...), user.Username, false)
	updatedLines = append(updatedLines, entries...)

	err = utils.WriteLinesToFile(pgHbaFilePath, updatedLines)
	if err != nil {
		return err
	}

	gplog.Info("Successfully updated %s for data directory %s", pgHbaConfFile, pgdata)
	return nil
}

func UpdateSegmentPgHbaConf(pgdata string, addrs []string, replication bool, coordinatorAddrs ...string) error {
	gplog.Info("Starting to update %s for data directory %s", pgHbaConfFile, pgdata)
	var entries []string

	if len(coordinatorAddrs) > 0 {
		entries = append(entries, createPgHbaEntries(coordinatorAddrs, "all", false)...)
	}

	user, err := utils.System.CurrentUser()
	if err != nil {
		return err
	}

	entries = append(entries, createPgHbaEntries(addrs, user.Username, replication)...)
	err = appendPgHbaEntries(pgdata, entries)
	if err != nil {
		return err
	}

	gplog.Info("Successfully updated %s for data directory %s", pgHbaConfFile, pgdata)
	return nil
}

func appendPgHbaEntries(pgdata string, entries []string) error {
	pgHbaConfFilePath := filepath.Join(pgdata, pgHbaConfFile)

	content, err := utils.System.ReadFile(pgHbaConfFilePath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(content), "\n")
	lines = append(lines, entries...)
	lines = removeDuplicates(lines)

	err = utils.WriteLinesToFile(pgHbaConfFilePath, lines)
	if err != nil {
		return err
	}

	return nil
}

func createPgHbaEntries(addrs []string, username string, replication bool) []string {
	var entries []string
	entryString := "host\t%s\t%s\t%s\ttrust"

	for _, addr := range addrs {
		entries = append(entries, fmt.Sprintf(entryString, "all", username, addr))
	}

	if replication {
		addrs = append([]string{"samehost"}, addrs...)
		for _, addr := range addrs {
			entries = append(entries, fmt.Sprintf(entryString, "replication", username, addr))
		}
	}

	return entries
}

func reFormatEntry(line string) string {
	return strings.Join(strings.Fields(line), "\t")
}

// RemoveSegmentPgHbaConf removes all non-localhost 'host replication' entries from
// pg_hba.conf. This covers both IP-based entries (written when --hba-hostnames is
// not set) and hostname-based entries (written when --hba-hostnames is set), without
// needing to know which mode was used during init-mirrors.
// Entries for samehost, local, localhost, and any loopback address in any notation
// (127.0.0.1, 127.0.0.1/32, 127.0.0.1/8, ::1, ::1/128, etc.) are always retained.
func RemoveSegmentPgHbaConf(pgdata string) error {
	pgHbaConfFilePath := filepath.Join(pgdata, pgHbaConfFile)
	gplog.Info("Removing mirror replication entries from %s for data directory %s", pgHbaConfFile, pgdata)

	content, err := utils.System.ReadFile(pgHbaConfFilePath)
	if err != nil {
		return err
	}

	var kept []string
	for _, line := range strings.Split(string(content), "\n") {
		if isNonLocalhostReplicationEntry(line) {
			gplog.Debug("Removing pg_hba.conf entry: %s", line)
			continue
		}
		kept = append(kept, line)
	}

	if err := utils.WriteLinesToFile(pgHbaConfFilePath, kept); err != nil {
		return err
	}

	gplog.Info("Successfully updated %s for data directory %s (removed mirror replication entries)", pgHbaConfFile, pgdata)
	return nil
}

// isNonLocalhostReplicationEntry returns true when the line is a 'host replication'
// entry whose address is not localhost-scoped. Comments and non-replication lines are
// never matched.
func isNonLocalhostReplicationEntry(line string) bool {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "#") {
		return false
	}
	fields := strings.Fields(trimmed)
	// Expected format: host replication <user> <addr> <method>
	if len(fields) < 5 {
		return false
	}
	if fields[0] != "host" || fields[1] != "replication" {
		return false
	}
	return !isLocalhostReplicationAddr(fields[3])
}

// isLocalhostReplicationAddr returns true when addr is a localhost-scoped value that
// must be preserved during mirror replication entry removal. Handles all common forms:
// - literals: samehost, local, localhost
// - bare loopback IPs: 127.0.0.1, ::1
// - CIDR with any prefix length: 127.0.0.1/32, 127.0.0.1/8, ::1/128
//
// This is intentionally more permissive than an exact-string map so that entries
// written by different tools (gpinitsystem, gpinitstandby, gprecoverseg) in varying
// notations are all correctly preserved.
func isLocalhostReplicationAddr(addr string) bool {
	switch addr {
	case "samehost", "local", "localhost":
		return true
	}
	// Try CIDR first (e.g. 127.0.0.1/32, 127.0.0.1/8, ::1/128).
	if ip, _, err := net.ParseCIDR(addr); err == nil {
		return ip.IsLoopback()
	}
	// Fall back to bare IP (e.g. 127.0.0.1, ::1).
	if ip := net.ParseIP(addr); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func removeDuplicates(entries []string) []string {
	var result []string
	existingEntries := make(map[string]bool)

	for _, entry := range entries {
		entry = strings.TrimSpace(entry)

		if strings.HasPrefix(entry, "#") {
			existingEntries[entry] = true
			result = append(result, entry)
			continue
		}

		entry = reFormatEntry(entry)
		if _, ok := existingEntries[entry]; !ok {
			existingEntries[entry] = true
			result = append(result, entry)
		}
	}

	return result
}
