package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

const (
	defaultWorkerCount        = 4
	progressTickerInterval    = 2 * time.Second
	fileChannelBufferMultiply = 16
)

// RemoveDirectoryWithProgress deletes a directory tree using a parallel worker pool,
// streaming ProgressMessage updates back to the caller every 2 seconds.
//
// Algorithm:
//  1. A quick pre-count walk enumerates total files so the progress bar can show %.
//  2. A file-walker goroutine traverses the tree with filepath.Walk, sending
//     file paths into a buffered channel.
//  3. workerCount goroutines consume the channel and call os.Remove on each file.
//  4. Directory entries are collected in a LIFO stack so that parent directories
//     are removed after their children once the walker has finished.
//  5. A 2-second ticker fires progress updates via stream.Send with Current and Total.
//  6. A final progress message with Current=Total is sent so the bar reaches 100%.
//  7. Context cancellation stops the walker early and drains workers safely.
func (s *Server) RemoveDirectoryWithProgress(req *idl.RemoveDirectoryWithProgressRequest, stream idl.Agent_RemoveDirectoryWithProgressServer) error {
	if req == nil {
		return fmt.Errorf("RemoveDirectoryWithProgress: request must not be nil")
	}
	if req.Path == "" {
		return fmt.Errorf("RemoveDirectoryWithProgress: path must not be empty")
	}

	ctx := stream.Context()

	// Derive the progress label early so it can be used in the early-return path below.
	// Prefer the caller-provided label (which may include a unique discriminator such as
	// content ID) to avoid collisions on segments that share a base name.
	progressLabel := req.Label
	if progressLabel == "" {
		progressLabel = fmt.Sprintf("removing %s", filepath.Base(req.Path))
	}

	// Skip if directory does not exist (idempotent).
	// Send a synthetic terminal progress message so that hub-side progress-bar consumers
	// can advance their summary counter for this segment rather than showing "error".
	if _, err := os.Lstat(req.Path); os.IsNotExist(err) {
		gplog.Info("RemoveDirectoryWithProgress: path %q does not exist, nothing to do", req.Path)
		_ = stream.Send(&idl.AgentReply{
			Message: &idl.AgentReply_ProgressMsg{
				ProgressMsg: &idl.ProgressMessage{
					Label:   progressLabel,
					Current: 1,
					Total:   1,
				},
			},
		})
		return nil
	}

	workerCount := int(req.WorkerCount)
	if workerCount <= 0 {
		workerCount = defaultWorkerCount
	}

	// Build a context that respects both the caller's context and an optional timeout.
	removeCtx := ctx
	var cancel context.CancelFunc
	if req.TimeoutSeconds > 0 {
		removeCtx, cancel = context.WithTimeout(ctx, time.Duration(req.TimeoutSeconds)*time.Second)
		defer cancel()
	}

	// Pre-count total files for accurate progress reporting.
	// Directories are not counted here; they are removed after files in LIFO order.
	var totalFiles int64
	_ = filepath.Walk(req.Path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			totalFiles++
		}
		return nil
	})

	// Counters for progress reporting.
	var filesRemoved atomic.Int64
	var dirsRemoved atomic.Int64

	// fileCh carries file paths to the worker pool.
	fileCh := make(chan string, workerCount*fileChannelBufferMultiply)

	// dirs is a LIFO stack of directory paths populated during the walk.
	// Directories are removed after all files are removed (stack ensures child-first order).
	var dirs []string

	// Launch the file-walker goroutine.
	walkErr := make(chan error, 1)
	go func() {
		defer close(fileCh)
		err := filepath.Walk(req.Path, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				gplog.Warn("RemoveDirectoryWithProgress: walk error at %q: %v", path, err)
				return nil // continue walking; accumulate errors at worker level
			}
			if removeCtx.Err() != nil {
				return removeCtx.Err()
			}
			if info.IsDir() {
				dirs = append(dirs, path)
				return nil
			}
			fileCh <- path
			return nil
		})
		walkErr <- err
	}()

	// Launch the worker pool.
	// workerErrCh is sized generously; workers use a non-blocking send so they
	// never deadlock on a full channel — excess errors are dropped after logging.
	workerDone := make(chan struct{}, workerCount)
	var workerErrors []error
	workerErrCh := make(chan error, workerCount*fileChannelBufferMultiply)

	for i := 0; i < workerCount; i++ {
		go func() {
			defer func() { workerDone <- struct{}{} }()
			for path := range fileCh {
				if removeCtx.Err() != nil {
					return
				}
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					ferr := fmt.Errorf("removing file %q: %w", path, err)
					select {
					case workerErrCh <- ferr:
					default:
						gplog.Warn("RemoveDirectoryWithProgress: error dropped (channel full): %v", ferr)
					}
					continue
				}
				filesRemoved.Add(1)
			}
		}()
	}

	// Progress ticker. Always include Total so the bar renders a percentage.
	ticker := time.NewTicker(progressTickerInterval)
	defer ticker.Stop()

	sendProgress := func(current, total int32) {
		msg := &idl.AgentReply{
			Message: &idl.AgentReply_ProgressMsg{
				ProgressMsg: &idl.ProgressMessage{
					Label:   progressLabel,
					Current: current,
					Total:   total,
				},
			},
		}
		if err := stream.Send(msg); err != nil {
			gplog.Warn("RemoveDirectoryWithProgress: failed to send progress: %v", err)
		}
	}

	// Wait for walker to finish, tick progress, and watch for cancellation.
	walkerFinished := false
	for !walkerFinished {
		select {
		case <-removeCtx.Done():
			gplog.Warn("RemoveDirectoryWithProgress: context cancelled for path %q", req.Path)
			// Drain fileCh so workers can exit.
			for range fileCh {
			}
			walkerFinished = true
		case err := <-walkErr:
			if err != nil && err != context.Canceled && err != context.DeadlineExceeded {
				gplog.Warn("RemoveDirectoryWithProgress: walk error: %v", err)
			}
			walkerFinished = true
		case <-ticker.C:
			sendProgress(int32(filesRemoved.Load()), int32(totalFiles))
		}
	}

	// Wait for all workers to finish.
	for i := 0; i < workerCount; i++ {
		<-workerDone
	}
	close(workerErrCh)
	for err := range workerErrCh {
		workerErrors = append(workerErrors, err)
	}

	if removeCtx.Err() == nil {
		// Remove directories in LIFO order (deepest child first).
		for i := len(dirs) - 1; i >= 0; i-- {
			if err := os.Remove(dirs[i]); err != nil && !os.IsNotExist(err) {
				workerErrors = append(workerErrors, fmt.Errorf("removing directory %q: %w", dirs[i], err))
			} else {
				dirsRemoved.Add(1)
			}
		}
	}

	if len(workerErrors) > 0 {
		return errors.Join(workerErrors...)
	}
	if removeCtx.Err() != nil {
		return fmt.Errorf("RemoveDirectoryWithProgress: timeout or cancellation while removing %q: %w", req.Path, removeCtx.Err())
	}

	gplog.Info("RemoveDirectoryWithProgress: removed %d files and %d directories from %q",
		filesRemoved.Load(), dirsRemoved.Load(), req.Path)

	// Send a final progress message with Current=Total so the bar auto-completes to 100%.
	removed := int32(filesRemoved.Load())
	total := int32(totalFiles)
	if removed > total {
		total = removed
	}
	sendProgress(total, total)
	return nil
}
