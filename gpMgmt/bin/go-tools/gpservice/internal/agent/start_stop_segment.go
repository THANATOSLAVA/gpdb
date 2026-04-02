package agent

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/postgres"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

/*
StartSegment implements agent RPC to start the segment.
Input: data-directory, wait and timeout.
Makes a call to pg_ctl start command
*/
func (s *Server) StartSegment(ctx context.Context, in *idl.StartSegmentRequest) (*idl.StartSegmentReply, error) {
	gplog.Debug("StartSegment: entry")
	if in == nil {
		gplog.Error("StartSegment: request is nil")
		return &idl.StartSegmentReply{}, fmt.Errorf("StartSegmentRequest is nil")
	}
	in.DataDir = strings.TrimSpace(in.DataDir)
	if in.DataDir == "" {
		gplog.Error("StartSegment: data directory is empty")
		return &idl.StartSegmentReply{}, fmt.Errorf("data directory is required and cannot be empty")
	}

	// Check if the segment is already running, or clean up stale postmaster.pid
	postmasterPidFile := filepath.Join(in.DataDir, constants.PostmasterPidFile)
	_, statErr := utils.System.Stat(postmasterPidFile)
	if statErr == nil {
		gplog.Debug("StartSegment: postmaster.pid exists at %s, reading", postmasterPidFile)
		content, err := utils.System.ReadFile(postmasterPidFile)
		if err != nil {
			gplog.Error("StartSegment: failed to read postmaster.pid for %s: %v", in.DataDir, err)
			return &idl.StartSegmentReply{}, fmt.Errorf("failed reading %s/postmaster.pid file. Instance could already be running. Error: %w", in.DataDir, err)
		}
		pidStr := strings.TrimSpace(strings.Split(string(content), "\n")[0])
		pid, parseErr := strconv.Atoi(pidStr)
		if parseErr != nil || pidStr == "" {
			gplog.Error("StartSegment: invalid pid in postmaster.pid for %s (pidStr=%q): %v", in.DataDir, pidStr, parseErr)
			return &idl.StartSegmentReply{}, fmt.Errorf("failed parsing %s/postmaster.pid file. Instance could already be running. Error: %w", in.DataDir, parseErr)
		}
		// TODO Check if the running is a postgres process
		if utils.CheckPid(pid) {
			gplog.Info("Segment already running for data directory %s (pid %d), skipping pg_ctl start", in.DataDir, pid)
			return &idl.StartSegmentReply{}, nil
		}
		gplog.Info("postmaster.pid present for data directory %s but process (pid %d) not found; removing stale file and starting segment", in.DataDir, pid)
		if removeErr := utils.System.Remove(postmasterPidFile); removeErr != nil {
			gplog.Error("StartSegment: failed to remove stale postmaster.pid for %s (pid %d): %v", in.DataDir, pid, removeErr)
			return &idl.StartSegmentReply{}, fmt.Errorf("failed deleting %s/postmaster.pid file. process (pid %d) not running. Could not remove file: %w", in.DataDir, pid, removeErr)
		}
	}

	gplog.Debug("StartSegment: running pg_ctl start for data directory: %s (wait=%v timeout=%d options=%q gpMirrorFastWait=%v)", in.DataDir, in.Wait, in.Timeout, in.Options, in.GetGpMirrorFastWait())
	pgCtlStartOptions := postgres.PgCtlStart{
		PgData:           in.DataDir,
		Wait:             in.Wait,
		Timeout:          int(in.Timeout),
		Options:          in.Options,
		GpMirrorFastWait: in.GetGpMirrorFastWait(),
		EnvVars:          in.GetEnvVars(),
	}
	out, err := utils.RunGpCommandContext(ctx, &pgCtlStartOptions, s.GpHome)
	if err != nil {
		gplog.Error("StartSegment: pg_ctl start failed for %s: %v", in.DataDir, err)
		return &idl.StartSegmentReply{}, utils.LogAndReturnError(fmt.Errorf("executing pg_ctl start: %s, logfile: %s, %w", out, pgCtlStartOptions.Logfile, err))
	}
	gplog.Debug("StartSegment: pg_ctl start succeeded, data dir: %s", in.DataDir)

	return &idl.StartSegmentReply{}, nil
}

/*
StopSegment implements agent RPC to stop the segment.
Input: data-directory, wait, timeout, and stop mode/options.
Makes a call to pg_ctl stop command
*/
func (s *Server) StopSegment(ctx context.Context, in *idl.StopSegmentRequest) (*idl.StopSegmentReply, error) {
	gplog.Debug("StopSegment: entry")
	if in == nil {
		gplog.Error("StopSegment: request is nil")
		return &idl.StopSegmentReply{}, fmt.Errorf("StopSegmentRequest is nil")
	}
	in.DataDir = strings.TrimSpace(in.DataDir)
	if in.DataDir == "" {
		gplog.Error("StopSegment: data directory is empty")
		return &idl.StopSegmentReply{}, fmt.Errorf("data directory is required and cannot be empty")
	}
	if in.Timeout <= 0 {
		gplog.Error("StopSegment: invalid timeout %d", in.Timeout)
		return &idl.StopSegmentReply{}, fmt.Errorf("timeout is required and cannot be empty")
	}
	gplog.Debug("StopSegment: pg_ctl stop dataDir=%s mode=%s timeout=%d", in.DataDir, in.Mode, in.Timeout)
	gplog.Info("Stopping segment for data directory: %s", in.DataDir)

	pgCtlStopOptions := postgres.PgCtlStop{
		PgData:  in.DataDir,
		Wait:    in.Wait,
		Timeout: int(in.Timeout),
		Options: in.Options,
		Mode:    in.Mode,
	}
	out, err := utils.RunGpCommandContext(ctx, &pgCtlStopOptions, s.GpHome)
	if err != nil {
		gplog.Error("StopSegment: pg_ctl stop failed for %s: %v", in.DataDir, err)
		return &idl.StopSegmentReply{}, utils.LogAndReturnError(fmt.Errorf("executing pg_ctl stop: %s, %w", out, err))
	}

	gplog.Debug("StopSegment: pg_ctl stop succeeded, data dir: %s", in.DataDir)
	gplog.Info("Successfully stopped segment for data directory: %s", in.DataDir)
	return &idl.StopSegmentReply{}, nil
}
