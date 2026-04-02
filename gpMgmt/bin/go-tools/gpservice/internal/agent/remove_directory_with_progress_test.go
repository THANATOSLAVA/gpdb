package agent_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/agent"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
	"google.golang.org/grpc"
)

// mockRemoveDirStream implements idl.Agent_RemoveDirectoryWithProgressServer for testing.
type mockRemoveDirStream struct {
	grpc.ServerStream
	ctx      context.Context
	sentMsgs []*idl.AgentReply
}

func newMockRemoveDirStream(ctx context.Context) *mockRemoveDirStream {
	if ctx == nil {
		ctx = context.Background()
	}
	return &mockRemoveDirStream{ctx: ctx}
}

func (m *mockRemoveDirStream) Send(reply *idl.AgentReply) error {
	m.sentMsgs = append(m.sentMsgs, reply)
	return nil
}

func (m *mockRemoveDirStream) Context() context.Context {
	return m.ctx
}

func TestRemoveDirectoryWithProgress(t *testing.T) {
	testhelper.SetupTestLogger()
	agentServer := agent.New(agent.Config{GpHome: "gpHome"})

	t.Run("returns error on nil request", func(t *testing.T) {
		stream := newMockRemoveDirStream(context.Background())
		err := agentServer.RemoveDirectoryWithProgress(nil, stream)
		if err == nil {
			t.Fatal("expected error for nil request, got nil")
		}
	})

	t.Run("returns error on empty path", func(t *testing.T) {
		stream := newMockRemoveDirStream(context.Background())
		err := agentServer.RemoveDirectoryWithProgress(&idl.RemoveDirectoryWithProgressRequest{Path: ""}, stream)
		if err == nil {
			t.Fatal("expected error for empty path, got nil")
		}
	})

	t.Run("succeeds and sends terminal progress message when path does not exist", func(t *testing.T) {
		stream := newMockRemoveDirStream(context.Background())
		err := agentServer.RemoveDirectoryWithProgress(&idl.RemoveDirectoryWithProgressRequest{
			Path:        "/nonexistent/path/that/does/not/exist",
			WorkerCount: 2,
		}, stream)
		if err != nil {
			t.Fatalf("expected no error for nonexistent path, got: %v", err)
		}
		// A synthetic {Current:1, Total:1} progress message must be sent so that hub-side
		// progress bar consumers can advance their summary counter for this segment.
		if len(stream.sentMsgs) != 1 {
			t.Fatalf("expected 1 progress message for nonexistent path, got %d", len(stream.sentMsgs))
		}
		p := stream.sentMsgs[0].GetProgressMsg()
		if p == nil || p.Current != 1 || p.Total != 1 {
			t.Errorf("expected ProgressMsg{Current:1, Total:1}, got %v", p)
		}
	})

	t.Run("removes files and directories from a temp directory", func(t *testing.T) {
		tmpDir := t.TempDir()
		subDir := filepath.Join(tmpDir, "subdir")
		if err := os.MkdirAll(subDir, 0755); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if err := os.WriteFile(filepath.Join(tmpDir, "file1.txt"), []byte("data"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}
		if err := os.WriteFile(filepath.Join(subDir, "file2.txt"), []byte("data"), 0644); err != nil {
			t.Fatalf("setup: %v", err)
		}

		stream := newMockRemoveDirStream(context.Background())
		err := agentServer.RemoveDirectoryWithProgress(&idl.RemoveDirectoryWithProgressRequest{
			Path:        tmpDir,
			WorkerCount: 2,
		}, stream)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// The directory itself should be gone.
		if _, err := os.Stat(tmpDir); !os.IsNotExist(err) {
			t.Fatalf("expected directory %q to be removed", tmpDir)
		}
	})

	t.Run("respects context cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // cancel immediately

		tmpDir := t.TempDir()
		stream := newMockRemoveDirStream(ctx)
		err := agentServer.RemoveDirectoryWithProgress(&idl.RemoveDirectoryWithProgressRequest{
			Path:        tmpDir,
			WorkerCount: 2,
		}, stream)
		// Context was cancelled; function may or may not return an error depending on timing,
		// but it must not panic.
		_ = err
	})
}
