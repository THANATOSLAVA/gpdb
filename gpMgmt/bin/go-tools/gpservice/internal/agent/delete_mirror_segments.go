package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// defaultBackupFilePatterns are case-insensitive substrings matched against
// directory entry base names during backup validation. Any directory whose
// base name contains one of these substrings is treated as a backup artifact.
// This matches the behaviour of gpdeletesystem which uses glob patterns
// *dump* and *backups* (e.g. "my_backups", "20240101_dump", "db_dumps").
var defaultBackupFilePatterns = []string{"backup", "dump"}

// DeleteMirrorSegments handles the Agent-side deletion of mirror segments.
//
// For each segment it:
//  1. (Optional) scans the data directory for backup files matching backupFilePatterns.
//  2. Deletes all tablespace directories via RemoveDirectoryWithProgress.
//  3. Deletes the primary data directory via RemoveDirectoryWithProgress.
//
// Segment-level concurrency is controlled by a semaphore of size SegmentBatchSize
// (default: constants.DefaultDeleteMirrorsSegmentBatchSize) so that at most N segments
// are processed concurrently per agent host. Per-directory deletions use workerCount
// goroutines inside RemoveDirectoryWithProgress.
func (s *Server) DeleteMirrorSegments(req *idl.DeleteMirrorSegmentsRequest, stream idl.Agent_DeleteMirrorSegmentsServer) error {
	if req == nil {
		return fmt.Errorf("DeleteMirrorSegments: request must not be nil")
	}

	ctx := stream.Context()

	segmentBatchSize := int(req.SegmentBatchSize)
	if segmentBatchSize <= 0 {
		segmentBatchSize = constants.DefaultDeleteMirrorsSegmentBatchSize
	}

	workerCount := int(req.WorkerCount)
	if workerCount <= 0 {
		workerCount = defaultWorkerCount
	}

	patterns := req.BackupFilePatterns
	if len(patterns) == 0 {
		patterns = defaultBackupFilePatterns
	}

	// Phase 1: validate backup files across all segments before deleting anything.
	if req.ValidateBackupFiles {
		var backupErrs []string
		for _, seg := range req.Segments {
			found, err := scanForBackupFiles(seg.DataDirectory, patterns)
			if err != nil {
				return fmt.Errorf("scanning backup files in segment %d (dbid=%d): %w", seg.ContentId, seg.Dbid, err)
			}
			if len(found) > 0 {
				backupErrs = append(backupErrs, fmt.Sprintf("dbid=%d content=%d dir=%q has backup files: %s",
					seg.Dbid, seg.ContentId, seg.DataDirectory, strings.Join(found, ", ")))
			}
		}
		if len(backupErrs) > 0 {
			return fmt.Errorf("backup files detected on mirror segments — re-run with --ignore-backup-files to proceed:\n%s",
				strings.Join(backupErrs, "\n"))
		}
	}

	if !req.DeleteDirectories {
		gplog.Info("DeleteMirrorSegments: deleteDirectories=false, skipping directory removal for %d segments", len(req.Segments))
		return nil
	}

	// Phase 2: delete directories concurrently, bounded by the semaphore.
	semaphore := make(chan struct{}, segmentBatchSize)
	var wg sync.WaitGroup
	errCh := make(chan error, len(req.Segments))

	for _, seg := range req.Segments {
		seg := seg
		wg.Add(1)
		go func() {
			defer wg.Done()
			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			if ctx.Err() != nil {
				return
			}

			if err := s.deleteSegmentDirectories(seg, stream, int32(workerCount), req.TimeoutSeconds); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)

	var errs []string
	for err := range errCh {
		errs = append(errs, err.Error())
	}
	if len(errs) > 0 {
		return fmt.Errorf("DeleteMirrorSegments: errors during directory deletion:\n%s", strings.Join(errs, "\n"))
	}

	return nil
}

// deleteSegmentDirectories removes the tablespace directories then the data directory
// for a single mirror segment, streaming progress for each removal.
func (s *Server) deleteSegmentDirectories(seg *idl.MirrorSegmentInfo, stream idl.Agent_DeleteMirrorSegmentsServer, workerCount int32, timeoutSeconds int64) error {
	label := fmt.Sprintf("content=%d dbid=%d", seg.ContentId, seg.Dbid)
	gplog.Info("DeleteMirrorSegments: deleting directories for %s", label)

	// Remove tablespace directories first.
	for _, tsDir := range seg.TablespaceDirectories {
		tsReq := &idl.RemoveDirectoryWithProgressRequest{
			Path:           tsDir,
			WorkerCount:    workerCount,
			TimeoutSeconds: timeoutSeconds,
		}
		if err := s.RemoveDirectoryWithProgress(tsReq, &forwardingAgentStream{Agent_DeleteMirrorSegmentsServer: stream}); err != nil {
			return fmt.Errorf("%s: removing tablespace directory %q: %w", label, tsDir, err)
		}
	}

	// Remove primary data directory.
	dataReq := &idl.RemoveDirectoryWithProgressRequest{
		Path:           seg.DataDirectory,
		WorkerCount:    workerCount,
		TimeoutSeconds: timeoutSeconds,
	}
	if err := s.RemoveDirectoryWithProgress(dataReq, &forwardingAgentStream{Agent_DeleteMirrorSegmentsServer: stream}); err != nil {
		return fmt.Errorf("%s: removing data directory %q: %w", label, seg.DataDirectory, err)
	}

	gplog.Info("DeleteMirrorSegments: finished deleting directories for %s", label)
	return nil
}

// scanForBackupFiles walks the given directory and returns the relative paths of any
// sub-directories whose base name contains one of the backup patterns
// (case-insensitive substring match). Only directories are checked — individual
// files (such as backup_label.old which PostgreSQL creates during replication)
// are ignored. This matches gpdeletesystem's behaviour which uses `find -type d`
// with glob patterns *dump* / *backups*, catching names like "my_backups",
// "20240101_dump", "db_dumps", "BACKUP_2024".
// When a matching directory is found its entire subtree is skipped (SkipDir).
func scanForBackupFiles(dataDir string, patterns []string) ([]string, error) {
	var found []string

	if _, err := os.Lstat(dataDir); os.IsNotExist(err) {
		return nil, nil
	}

	err := filepath.Walk(dataDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		rel, _ := filepath.Rel(dataDir, path)
		if rel == "." {
			return nil // skip the root itself
		}
		// Only match directories — individual files like backup_label.old are
		// standard PostgreSQL/Greenplum files and must not be flagged.
		if !info.IsDir() {
			return nil
		}
		baseLower := strings.ToLower(filepath.Base(rel))
		for _, pattern := range patterns {
			if strings.Contains(baseLower, strings.ToLower(pattern)) {
				found = append(found, rel)
				return filepath.SkipDir
			}
		}
		return nil
	})
	return found, err
}

// forwardingAgentStream adapts Agent_DeleteMirrorSegmentsServer so it satisfies
// Agent_RemoveDirectoryWithProgressServer. This lets deleteSegmentDirectories call
// RemoveDirectoryWithProgress directly and forward progress messages on the same stream.
// It embeds Agent_DeleteMirrorSegmentsServer which already embeds grpc.ServerStream,
// satisfying all interface methods (including Context()) transparently.
type forwardingAgentStream struct {
	idl.Agent_DeleteMirrorSegmentsServer
}

// Compile-time assertion: forwardingAgentStream must satisfy the target stream interface.
var _ idl.Agent_RemoveDirectoryWithProgressServer = &forwardingAgentStream{}

func (f *forwardingAgentStream) Send(reply *idl.AgentReply) error {
	return f.Agent_DeleteMirrorSegmentsServer.Send(reply)
}
