package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/agent"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
	"google.golang.org/grpc"
)

// mockDeleteMirrorStream implements idl.Agent_DeleteMirrorSegmentsServer for testing.
type mockDeleteMirrorStream struct {
	grpc.ServerStream
	ctx      context.Context
	sentMsgs []*idl.AgentReply
}

func newMockDeleteMirrorStream(ctx context.Context) *mockDeleteMirrorStream {
	if ctx == nil {
		ctx = context.Background()
	}
	return &mockDeleteMirrorStream{ctx: ctx}
}

func (m *mockDeleteMirrorStream) Send(reply *idl.AgentReply) error {
	m.sentMsgs = append(m.sentMsgs, reply)
	return nil
}

func (m *mockDeleteMirrorStream) Context() context.Context {
	return m.ctx
}

func TestDeleteMirrorSegments(t *testing.T) {
	testhelper.SetupTestLogger()
	agentServer := agent.New(agent.Config{GpHome: "gpHome"})

	t.Run("returns error on nil request", func(t *testing.T) {
		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(nil, stream)
		if err == nil {
			t.Fatal("expected error for nil request, got nil")
		}
	})

	t.Run("succeeds with no segments and deleteDirectories=false", func(t *testing.T) {
		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments:          []*idl.MirrorSegmentInfo{},
			DeleteDirectories: false,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("deleteDirectories=false skips removal", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Create a file that should remain because we are not deleting directories.
		keepFile := filepath.Join(tmpDir, "keep.txt")
		if err := os.WriteFile(keepFile, []byte("data"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			DeleteDirectories: false,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// File should still exist because deleteDirectories is false.
		if _, err := os.Stat(keepFile); os.IsNotExist(err) {
			t.Fatal("expected file to remain when deleteDirectories=false")
		}
	})

	t.Run("deleteDirectories=true removes the data directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "data.txt"), []byte("segment data"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			DeleteDirectories: true,
			WorkerCount:       2,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if _, statErr := os.Stat(tmpDir); !os.IsNotExist(statErr) {
			t.Fatalf("expected directory %q to be deleted", tmpDir)
		}
	})

	t.Run("validateBackupFiles returns error when backup files exist", func(t *testing.T) {
		tmpDir := t.TempDir()
		backupDir := filepath.Join(tmpDir, "backups")
		if err := os.MkdirAll(backupDir, 0755); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if err := os.WriteFile(filepath.Join(backupDir, "backup.tar"), []byte("backup"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			ValidateBackupFiles: true,
			DeleteDirectories:   true,
		}, stream)
		if err == nil {
			t.Fatal("expected error when backup files exist, got nil")
		}
		if !strings.Contains(err.Error(), "backup files detected") {
			t.Fatalf("expected 'backup files detected' in error, got: %v", err)
		}
	})

	t.Run("validateBackupFiles returns error when empty backup directory exists", func(t *testing.T) {
		// An empty "backups/" directory is still a backup artifact and must be detected.
		tmpDir := t.TempDir()
		backupDir := filepath.Join(tmpDir, "backups")
		if err := os.MkdirAll(backupDir, 0755); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			ValidateBackupFiles: true,
			DeleteDirectories:   false,
		}, stream)
		if err == nil {
			t.Fatal("expected error when empty backup directory exists, got nil")
		}
		if !strings.Contains(err.Error(), "backup files detected") {
			t.Fatalf("expected 'backup files detected' in error, got: %v", err)
		}
	})

	// Glob-style pattern matching tests — any directory whose base name contains
	// "backup" or "dump" (case-insensitive) must be detected.
	backupDirCases := []struct {
		name    string
		dirName string
		wantErr bool
	}{
		{"prefix backup (my_backups)", "my_backups", true},
		{"suffix backup (BACKUP_2024 upper-case)", "BACKUP_2024", true},
		{"exact backup (backups)", "backups", true},
		{"exact dump (db_dumps)", "db_dumps", true},
		{"prefix dump (dump_2024)", "dump_2024", true},
		{"suffix dump (20240101_dump)", "20240101_dump", true},
		{"mixed case dump (MyDumpDir)", "MyDumpDir", true},
		{"unrelated dir (regular_data)", "regular_data", false},
		{"unrelated dir (pg_wal)", "pg_wal", false},
	}
	for _, tc := range backupDirCases {
		tc := tc
		t.Run("glob pattern: "+tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			matchDir := filepath.Join(tmpDir, tc.dirName)
			if err := os.MkdirAll(matchDir, 0755); err != nil {
				t.Fatalf("setup: %v", err)
			}
			// Add a standard PostgreSQL file that must not be flagged regardless
			// of its name. backup_label.old is written by pg_basebackup.
			if err := os.WriteFile(filepath.Join(tmpDir, "backup_label.old"), []byte(""), 0644); err != nil {
				t.Fatalf("setup backup_label.old: %v", err)
			}

			stream := newMockDeleteMirrorStream(context.Background())
			err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
				Segments: []*idl.MirrorSegmentInfo{
					{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
				},
				ValidateBackupFiles: true,
				DeleteDirectories:   false,
			}, stream)
			if tc.wantErr && err == nil {
				t.Fatalf("expected backup-detection error for dir %q, got nil", tc.dirName)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error for dir %q: %v", tc.dirName, err)
			}
			if tc.wantErr && err != nil && !strings.Contains(err.Error(), "backup files detected") {
				t.Fatalf("expected 'backup files detected' in error for dir %q, got: %v", tc.dirName, err)
			}
		})
	}

	t.Run("validateBackupFiles does not flag backup_label.old file", func(t *testing.T) {
		// backup_label.old is a standard PostgreSQL file written by pg_basebackup
		// during streaming replication setup. It must NOT be treated as a user backup.
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "backup_label.old"), []byte("LABEL: base backup"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			ValidateBackupFiles: true,
			DeleteDirectories:   false,
		}, stream)
		if err != nil {
			t.Fatalf("backup_label.old should not be flagged as backup artifact, got error: %v", err)
		}
	})

	t.Run("skips backup validation when validateBackupFiles is false", func(t *testing.T) {
		tmpDir := t.TempDir()
		backupDir := filepath.Join(tmpDir, "backups")
		if err := os.MkdirAll(backupDir, 0755); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: tmpDir},
			},
			ValidateBackupFiles: false, // skip validation — equivalent to IgnoreBackupFiles=true
			DeleteDirectories:   true,
			WorkerCount:         2,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error when backup validation is disabled: %v", err)
		}
	})

	t.Run("removes tablespace directories before data directory", func(t *testing.T) {
		dataDir := t.TempDir()
		tsDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tsDir, "ts_file.txt"), []byte("ts"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockDeleteMirrorStream(context.Background())
		err := agentServer.DeleteMirrorSegments(&idl.DeleteMirrorSegmentsRequest{
			Segments: []*idl.MirrorSegmentInfo{
				{Dbid: 2, ContentId: 0, DataDirectory: dataDir, TablespaceDirectories: []string{tsDir}},
			},
			DeleteDirectories: true,
			WorkerCount:       2,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if _, err := os.Stat(tsDir); !os.IsNotExist(err) {
			t.Fatalf("expected tablespace directory %q to be removed", tsDir)
		}
		if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
			t.Fatalf("expected data directory %q to be removed", dataDir)
		}
	})
}
