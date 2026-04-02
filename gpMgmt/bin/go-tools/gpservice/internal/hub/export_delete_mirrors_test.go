package hub

import (
	"context"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
)

// IsAlreadyStoppedError exports the unexported predicate for white-box unit tests.
var IsAlreadyStoppedError = isAlreadyStoppedError

// AcquireDeleteMirrorsOpLock and ReleaseDeleteMirrorsOpLock allow tests to hold
// the operation mutex so they can verify that concurrent invocations are rejected.
func AcquireDeleteMirrorsOpLock() { deleteMirrorsOpMu.Lock() }
func ReleaseDeleteMirrorsOpLock() { deleteMirrorsOpMu.Unlock() }

// SetServerConns replaces the Hub's agent connections for unit testing.
func SetServerConns(s *Server, conns []*Connection) { s.Conns = conns }

// RollbackPreCatalog exposes the unexported method for unit testing.
// Tests inject mock connections via SetServerConns and this wrapper bridges them
// via s.Conns so the internal conns parameter is satisfied without changing test APIs.
// stoppedMirrors is the subset of mirrors that were actually stopped by this operation;
// pass mirrors itself to simulate the case where all mirrors were stopped.
// pgHbaUpdated must be true only when updatePgHbaForMirrors(remove=true) already ran.
func RollbackPreCatalog(s *Server, ctx context.Context, gparray *greenplum.GpArray, mirrors []greenplum.Segment, stoppedMirrors []greenplum.Segment, coordinatorDataDir string, pgHbaUpdated bool) error {
	return s.rollbackPreCatalog(ctx, s.Conns, gparray, mirrors, stoppedMirrors, coordinatorDataDir, pgHbaUpdated)
}

// UpdatePgHbaForMirrors exposes the unexported method for unit testing.
func UpdatePgHbaForMirrors(s *Server, ctx context.Context, gparray *greenplum.GpArray, mirrors []greenplum.Segment, remove bool) error {
	return s.updatePgHbaForMirrors(ctx, s.Conns, gparray, mirrors, remove)
}

// StopMirrorsIdempotent exposes the unexported method for unit testing.
// It fans out StopSegment RPCs, treating "already stopped" errors as non-fatal.
func StopMirrorsIdempotent(s *Server, ctx context.Context, mirrors []*idl.Segment) error {
	return s.stopMirrorsIdempotent(ctx, s.Conns, mirrors)
}

// DeleteMirrorDirectories exposes deleteMirrorDirectories for unit testing.
func DeleteMirrorDirectories(s *Server, ctx context.Context, hubStream *HubStream, mirrors []greenplum.Segment, tsDirsByDbid map[int32][]string, segmentBatchSize, dirTimeout int64) []error {
	return s.deleteMirrorDirectories(ctx, s.Conns, hubStream, mirrors, tsDirsByDbid, segmentBatchSize, dirTimeout)
}

// NewDeleteMirrorsStateManagerForTest exposes newDeleteMirrorsStateManager for white-box tests.
func NewDeleteMirrorsStateManagerForTest(mirrors []greenplum.Segment, tsDirsByDbid map[int32][]string, catalogOnly bool, masterDataDir string) (*program.StateManager, error) {
	return newDeleteMirrorsStateManager(mirrors, tsDirsByDbid, catalogOnly, masterDataDir)
}

// CheckPrimaryLivenessForTest exposes checkPrimaryLiveness for white-box unit tests.
// Pass a nil conn to exercise the liveness-failure path without a real cluster;
// pass nil stream so tests do not need a real gRPC stream.
func CheckPrimaryLivenessForTest(ctx context.Context, coordinatorDataDir string, conn *utils.DBConnWithContext) error {
	return checkPrimaryLiveness(ctx, coordinatorDataDir, conn, nil)
}

// SetLivenessRetryIntervalForTest overrides livenessRetryInterval so unit tests
// complete immediately without sleeping.
func SetLivenessRetryIntervalForTest(d time.Duration) {
	livenessRetryInterval = d
}

// HubStreamSender is the send-only subset of a Hub streaming RPC needed by HubStream.
// Exposed so external test packages can wrap a recording mock without importing unexported types.
type HubStreamSender interface {
	Send(*idl.HubReply) error
}

// NewHubStreamForTest wraps s in a HubStream for unit tests.
func NewHubStreamForTest(s HubStreamSender) HubStream {
	return NewHubStream(s)
}
