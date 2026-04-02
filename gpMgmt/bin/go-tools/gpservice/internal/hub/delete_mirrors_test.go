package hub_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	grpcStatus "google.golang.org/grpc/status"
)

// mockDeleteMirrorsHubStream implements idl.Hub_DeleteMirrorsServer for testing.
type mockDeleteMirrorsHubStream struct {
	grpc.ServerStream
	ctx      context.Context
	sentMsgs []*idl.HubReply
}

func newMockDeleteMirrorsHubStream(ctx context.Context) *mockDeleteMirrorsHubStream {
	if ctx == nil {
		ctx = context.Background()
	}
	return &mockDeleteMirrorsHubStream{ctx: ctx}
}

func (m *mockDeleteMirrorsHubStream) Send(reply *idl.HubReply) error {
	m.sentMsgs = append(m.sentMsgs, reply)
	return nil
}

func (m *mockDeleteMirrorsHubStream) Context() context.Context       { return m.ctx }
func (m *mockDeleteMirrorsHubStream) SendMsg(_ interface{}) error    { return nil }
func (m *mockDeleteMirrorsHubStream) RecvMsg(_ interface{}) error    { return nil }
func (m *mockDeleteMirrorsHubStream) SendHeader(_ metadata.MD) error { return nil }
func (m *mockDeleteMirrorsHubStream) SetHeader(_ metadata.MD) error  { return nil }
func (m *mockDeleteMirrorsHubStream) SetTrailer(_ metadata.MD)       {}

func TestDeleteMirrorsRequestValidation(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("returns error on nil request", func(t *testing.T) {
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		stream := newMockDeleteMirrorsHubStream(context.Background())

		err := hubServer.DeleteMirrors(nil, stream)
		if err == nil {
			t.Fatal("expected error for nil request, got nil")
		}
	})
}

func TestIsAlreadyStoppedError(t *testing.T) {
	testhelper.SetupTestLogger()

	cases := []struct {
		name string
		msg  string
		want bool
	}{
		{
			name: "PID file does not exist (standard format)",
			msg:  `pg_ctl: PID file "/data/gpseg0/postmaster.pid" does not exist`,
			want: true,
		},
		{
			name: "PID file cannot be opened (alternate pg_ctl format)",
			msg:  `pg_ctl: could not open PID file "/data/gpseg0/postmaster.pid": No such file or directory`,
			want: true,
		},
		{
			name: "stale PID — could not send stop signal",
			msg:  `pg_ctl: could not send stop signal (PID: 2219): No such process`,
			want: true,
		},
		{
			name: "data directory itself does not exist",
			msg:  `pg_ctl: directory "/data/gpseg0" does not exist`,
			want: true,
		},
		{
			name: "real stop failure — different error",
			msg:  `pg_ctl: server did not shut down in time`,
			want: false,
		},
		{
			name: "empty error",
			msg:  "",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := hub.IsAlreadyStoppedError(errors.New(tc.msg))
			if got != tc.want {
				t.Fatalf("IsAlreadyStoppedError(%q) = %v, want %v", tc.msg, got, tc.want)
			}
		})
	}
}

func TestNewDeleteMirrorsStateManagerPersistsMasterDataDir(t *testing.T) {
	testhelper.SetupTestLogger()
	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	mirrors := []greenplum.Segment{
		{Dbid: 2, Content: 0, Hostname: "sdw1", DataDir: "/data/mirror/gpseg0"},
	}
	masterDataDir := "/data/master/gpseg-1"

	sm, err := hub.NewDeleteMirrorsStateManagerForTest(mirrors, map[int32][]string{}, false, masterDataDir)
	if err != nil {
		t.Fatalf("NewDeleteMirrorsStateManagerForTest: %v", err)
	}
	defer func() { _ = sm.Close() }()

	got, getErr := sm.Get("master_data_dir")
	if getErr != nil {
		t.Fatalf("Get master_data_dir: %v", getErr)
	}
	if got != masterDataDir {
		t.Fatalf("expected master_data_dir=%q, got %q", masterDataDir, got)
	}
}

func TestCleanDeleteMirrorsNoStateFile(t *testing.T) {
	testhelper.SetupTestLogger()
	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	t.Run("returns NotFound when no state file exists", func(t *testing.T) {
		// Ensure no stale state file.
		path, err := greenplum.GetMirrorDeleteStateFilepath()
		if err != nil {
			t.Fatalf("GetMirrorDeleteStateFilepath: %v", err)
		}
		_ = os.Remove(path)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

		reply, err := hubServer.CleanDeleteMirrors(context.Background(), &idl.CleanDeleteMirrorsRequest{})
		if reply != nil {
			t.Errorf("expected nil reply when no state file, got: %v", reply)
		}
		if err == nil {
			t.Fatal("expected NotFound error when no state file, got nil")
		}
		if grpcStatus.Code(err) != codes.NotFound {
			t.Errorf("expected codes.NotFound, got: %v", grpcStatus.Code(err))
		}
	})
}

func TestDeleteMirrorsConcurrentRejection(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("rejects a second concurrent DeleteMirrors call", func(t *testing.T) {
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

		// Acquire the exported op-lock directly so we can simulate a running operation.
		hub.AcquireDeleteMirrorsOpLock()
		defer hub.ReleaseDeleteMirrorsOpLock()

		stream := newMockDeleteMirrorsHubStream(context.Background())
		err := hubServer.DeleteMirrors(&idl.DeleteMirrorsRequest{}, stream)
		if err == nil {
			t.Fatal("expected FailedPrecondition error for concurrent invocation, got nil")
		}
		if grpcStatus.Code(err) != codes.FailedPrecondition {
			t.Errorf("expected codes.FailedPrecondition, got: %v", grpcStatus.Code(err))
		}
	})
}

// newTestGpArrayForMirrors builds a minimal GpArray with one primary/mirror pair
// for use in updatePgHbaForMirrors and rollbackPreCatalog tests.
func newTestGpArrayForMirrors() (*greenplum.GpArray, []greenplum.Segment) {
	primary := &greenplum.Segment{
		Dbid: 2, Content: 0, Role: constants.RolePrimary, PreferredRole: constants.RolePrimary,
		Port: 7001, Hostname: "sdw1", Address: "sdw1", DataDir: "/data/primary/gpseg0", Status: "u", Mode: "s",
	}
	mirror := &greenplum.Segment{
		Dbid: 4, Content: 0, Role: constants.RoleMirror, PreferredRole: constants.RoleMirror,
		Port: 7003, Hostname: "sdw2", Address: "sdw2", DataDir: "/data/mirror/gpseg0", Status: "u", Mode: "s",
	}
	gparray := &greenplum.GpArray{
		SegmentPairs: []greenplum.SegmentPair{{Primary: primary, Mirror: mirror}},
	}
	return gparray, []greenplum.Segment{*mirror}
}

func TestUpdatePgHbaForMirrors(t *testing.T) {
	testhelper.SetupTestLogger()

	gparray, mirrors := newTestGpArrayForMirrors()

	// mirrorIPAddrs are the interface IPs returned by the mock GetInterfaceAddrs RPC
	// for the mirror host sdw2. Only the restore path (remove=false) calls GetInterfaceAddrs.
	mirrorIPAddrs := []string{"172.18.0.3", "172.18.0.4"}

	t.Run("sends remove=true RPC to primary without calling GetInterfaceAddrs", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw2 := mock_idl.NewMockAgentClient(ctrl)

		// GetInterfaceAddrs must NOT be called for the remove path: the agent removes
		// all non-localhost replication entries without needing an address set.

		// UpdatePgHbaConfAndReload is called on the primary host (sdw1) with Remove=true.
		// Addrs is empty because removal is address-independent.
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *idl.UpdatePgHbaConfRequest, _ ...interface{}) (*idl.UpdatePgHbaConfResponse, error) {
				if req.Pgdata != "/data/primary/gpseg0" {
					t.Errorf("unexpected Pgdata: %q", req.Pgdata)
				}
				if !req.Replication || !req.Remove {
					t.Errorf("expected Replication=true Remove=true, got Replication=%v Remove=%v", req.Replication, req.Remove)
				}
				return &idl.UpdatePgHbaConfResponse{}, nil
			})

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		err := hub.UpdatePgHbaForMirrors(hubServer, context.Background(), gparray, mirrors, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("sends remove=false RPC to primary using mirror interface IPs (restore path)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw2 := mock_idl.NewMockAgentClient(ctrl)

		// GetInterfaceAddrs is called on the mirror host (sdw2) only for the restore path.
		sdw2.EXPECT().GetInterfaceAddrs(gomock.Any(), &idl.GetInterfaceAddrsRequest{}).
			Return(&idl.GetInterfaceAddrsResponse{Addrs: mirrorIPAddrs}, nil)

		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			Return(&idl.UpdatePgHbaConfResponse{}, nil)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		err := hub.UpdatePgHbaForMirrors(hubServer, context.Background(), gparray, mirrors, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

// newTestGpArraySingleNode builds a GpArray where all primaries and mirrors
// share a single host — the typical local demo-cluster topology.
func newTestGpArraySingleNode() (*greenplum.GpArray, []greenplum.Segment) {
	mkPrimary := func(dbid, content int, pgdata string) *greenplum.Segment {
		return &greenplum.Segment{
			Dbid: dbid, Content: content, Role: constants.RolePrimary, PreferredRole: constants.RolePrimary,
			Port: 7002 + content, Hostname: "sdw1", Address: "sdw1", DataDir: pgdata, Status: "u", Mode: "s",
		}
	}
	mkMirror := func(dbid, content int, pgdata string) *greenplum.Segment {
		return &greenplum.Segment{
			Dbid: dbid, Content: content, Role: constants.RoleMirror, PreferredRole: constants.RoleMirror,
			Port: 7005 + content, Hostname: "sdw1", Address: "sdw1", DataDir: pgdata, Status: "u", Mode: "s",
		}
	}
	gparray := &greenplum.GpArray{
		SegmentPairs: []greenplum.SegmentPair{
			{Primary: mkPrimary(2, 0, "/data/primary/gpseg0"), Mirror: mkMirror(5, 0, "/data/mirror/gpseg0")},
			{Primary: mkPrimary(3, 1, "/data/primary/gpseg1"), Mirror: mkMirror(6, 1, "/data/mirror/gpseg1")},
			{Primary: mkPrimary(4, 2, "/data/primary/gpseg2"), Mirror: mkMirror(7, 2, "/data/mirror/gpseg2")},
		},
	}
	mirrors := []greenplum.Segment{
		*gparray.SegmentPairs[0].Mirror,
		*gparray.SegmentPairs[1].Mirror,
		*gparray.SegmentPairs[2].Mirror,
	}
	return gparray, mirrors
}

func TestUpdatePgHbaForMirrorsSingleNode(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("single-node: sends one UpdatePgHbaConfAndReload per primary pgdata (remove=true)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArraySingleNode()

		// On a single-node cluster there is only one agent connection (sdw1).
		// GetInterfaceAddrs must NOT be called for remove=true.
		// UpdatePgHbaConfAndReload must be called once per primary segment (3 times),
		// one for each distinct pgdata on the same host.
		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		var mu sync.Mutex
		expectedPgdatas := map[string]bool{
			"/data/primary/gpseg0": false,
			"/data/primary/gpseg1": false,
			"/data/primary/gpseg2": false,
		}
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, req *idl.UpdatePgHbaConfRequest, _ ...interface{}) (*idl.UpdatePgHbaConfResponse, error) {
				mu.Lock()
				defer mu.Unlock()
				if _, ok := expectedPgdatas[req.Pgdata]; !ok {
					t.Errorf("unexpected Pgdata: %q", req.Pgdata)
				}
				if expectedPgdatas[req.Pgdata] {
					t.Errorf("duplicate UpdatePgHbaConfAndReload call for Pgdata %q", req.Pgdata)
				}
				expectedPgdatas[req.Pgdata] = true
				if !req.Replication || !req.Remove {
					t.Errorf("expected Replication=true Remove=true, got Replication=%v Remove=%v", req.Replication, req.Remove)
				}
				return &idl.UpdatePgHbaConfResponse{}, nil
			}).Times(3)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
		})

		err := hub.UpdatePgHbaForMirrors(hubServer, context.Background(), gparray, mirrors, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		mu.Lock()
		defer mu.Unlock()
		for pgdata, called := range expectedPgdatas {
			if !called {
				t.Errorf("UpdatePgHbaConfAndReload was NOT called for Pgdata %q", pgdata)
			}
		}
	})

	t.Run("single-node: sends one UpdatePgHbaConfAndReload per primary pgdata (restore=false)", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArraySingleNode()
		mirrorIPAddrs := []string{"172.18.0.2"}

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		// On single-node: sdw1 is both the mirror host and primary host.
		// GetInterfaceAddrs is called once (sdw1 is the only connection and it is a mirror host).
		sdw1.EXPECT().GetInterfaceAddrs(gomock.Any(), &idl.GetInterfaceAddrsRequest{}).
			Return(&idl.GetInterfaceAddrsResponse{Addrs: mirrorIPAddrs}, nil)

		// UpdatePgHbaConfAndReload must be called 3 times, once per primary pgdata.
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			Return(&idl.UpdatePgHbaConfResponse{}, nil).Times(3)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
		})

		err := hub.UpdatePgHbaForMirrors(hubServer, context.Background(), gparray, mirrors, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestRollbackPreCatalog(t *testing.T) {
	testhelper.SetupTestLogger()

	// rollbackPreCatalog calls TriggerFtsProbe which opens its own coordinator
	// connection. Passing an empty coordinatorDataDir causes TriggerFtsProbe to
	// fail, which is treated as gplog.Warn (non-fatal) and not returned.
	const emptyCoordDir = ""

	// mirrorIPAddrs are the interface IPs returned by the mock GetInterfaceAddrs RPC
	// for sdw2 (the mirror host). rollbackPreCatalog calls updatePgHbaForMirrors(remove=false)
	// which uses GetInterfaceAddrs to re-add replication entries using current IPs.
	mirrorIPAddrs := []string{"172.18.0.3", "172.18.0.4"}

	t.Run("restores pg_hba first then restarts mirrors when pgHbaUpdated is true", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArrayForMirrors()

		// gomock enforces call order within sdw2: GetInterfaceAddrs (pg_hba restore) must
		// come BEFORE StartSegment (restart), matching the corrected rollback order.
		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		gomock.InOrder(
			// Step 1: pg_hba restore calls GetInterfaceAddrs on mirror host.
			sdw2.EXPECT().GetInterfaceAddrs(gomock.Any(), &idl.GetInterfaceAddrsRequest{}).
				Return(&idl.GetInterfaceAddrsResponse{Addrs: mirrorIPAddrs}, nil),
			// Step 2: restart mirror via StartSegment.
			sdw2.EXPECT().StartSegment(gomock.Any(), &idl.StartSegmentRequest{
				DataDir: "/data/mirror/gpseg0",
				Wait:    true,
				Options: "-c gp_role=execute",
				Timeout: constants.DefaultClusterStartTimeout,
			}).Return(&idl.StartSegmentReply{}, nil),
		)

		// UpdatePgHbaConfAndReload (restore) on the primary's host sdw1 — step 1.
		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			Return(&idl.UpdatePgHbaConfResponse{}, nil)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		// stoppedMirrors == mirrors, pgHbaUpdated=true: both pg_hba restore and restart run.
		err := hub.RollbackPreCatalog(hubServer, context.Background(), gparray, mirrors, mirrors, emptyCoordDir, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("skips pg_hba restore when pgHbaUpdated is false", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArrayForMirrors()

		// sdw2 receives StartSegment (mirrors were stopped) but NOT GetInterfaceAddrs
		// because pgHbaUpdated=false means pg_hba was never modified.
		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().StartSegment(gomock.Any(), gomock.Any()).
			Return(&idl.StartSegmentReply{}, nil)

		// sdw1 must NOT receive UpdatePgHbaConfAndReload because pgHbaUpdated=false.
		sdw1 := mock_idl.NewMockAgentClient(ctrl)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		err := hub.RollbackPreCatalog(hubServer, context.Background(), gparray, mirrors, mirrors, emptyCoordDir, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("skips StartSegment when no mirrors were stopped by this operation", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArrayForMirrors()

		// sdw2 must NOT receive StartSegment: mirrors were already down.
		// But it DOES receive GetInterfaceAddrs for the pg_hba restore (pgHbaUpdated=true).
		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().GetInterfaceAddrs(gomock.Any(), &idl.GetInterfaceAddrsRequest{}).
			Return(&idl.GetInterfaceAddrsResponse{Addrs: mirrorIPAddrs}, nil)

		// pg_hba restore runs on sdw1 because pgHbaUpdated=true.
		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			Return(&idl.UpdatePgHbaConfResponse{}, nil)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		// stoppedMirrors is empty: mirrors were already down before the operation.
		err := hub.RollbackPreCatalog(hubServer, context.Background(), gparray, mirrors, nil, emptyCoordDir, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("returns error when StartSegment fails", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gparray, mirrors := newTestGpArrayForMirrors()

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		// GetInterfaceAddrs is called on sdw2 FIRST (pg_hba restore runs before restart).
		gomock.InOrder(
			sdw2.EXPECT().GetInterfaceAddrs(gomock.Any(), &idl.GetInterfaceAddrsRequest{}).
				Return(&idl.GetInterfaceAddrsResponse{Addrs: mirrorIPAddrs}, nil),
			sdw2.EXPECT().StartSegment(gomock.Any(), gomock.Any()).
				Return(nil, errors.New("pg_ctl: segment failed to start")),
		)

		// pg_hba restore runs on sdw1 first (errors.Join collects both pg_hba and restart errors).
		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().UpdatePgHbaConfAndReload(gomock.Any(), gomock.Any()).
			Return(&idl.UpdatePgHbaConfResponse{}, nil)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{AgentClient: sdw1, Hostname: "sdw1"},
			{AgentClient: sdw2, Hostname: "sdw2"},
		})

		// pgHbaUpdated=true, stoppedMirrors==mirrors: pg_hba restored first, then StartSegment attempted.
		err := hub.RollbackPreCatalog(hubServer, context.Background(), gparray, mirrors, mirrors, emptyCoordDir, true)
		if err == nil {
			t.Fatal("expected error when StartSegment fails, got nil")
		}
		if !strings.Contains(err.Error(), "restarting mirrors") {
			t.Fatalf("expected error to mention 'restarting mirrors', got: %v", err)
		}
	})
}

// TestCleanDeleteMirrors tests the CleanDeleteMirrors RPC state-machine paths
// that do not require a live agent connection (DialAllAgents is not called).
// The pre-catalog and post-catalog forward-recovery paths call DialAllAgents
// internally and are covered by integration tests against a real cluster.
func TestCleanDeleteMirrors(t *testing.T) {
	testhelper.SetupTestLogger()
	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	// writeStateFile creates a state file with the given flags and mirror list.
	// stoppedMirrors is the subset of mirrors that were actually stopped (mirrors_stopped).
	// pgHbaUpdated indicates whether pg_hba.conf was updated by the interrupted operation.
	writeStateFile := func(t *testing.T, catalogUpdated, slotsDropped, catalogOnly, pgHbaUpdated bool, mirrors, stoppedMirrors []greenplum.Segment) {
		t.Helper()
		sm, err := program.NewStateManager(constants.GpctlDeleteMirrorsStateFile, true)
		if err != nil {
			t.Fatalf("failed to create state file: %v", err)
		}
		defer func() { _ = sm.Close() }()
		boolStr := func(b bool) string {
			if b {
				return "true"
			}
			return "false"
		}
		for key, val := range map[string]string{
			"catalog_updated": boolStr(catalogUpdated),
			"slots_dropped":   boolStr(slotsDropped),
			"catalog_only":    boolStr(catalogOnly),
			"pg_hba_updated":  boolStr(pgHbaUpdated),
			"master_data_dir": "/data/master/gpseg-1",
		} {
			if putErr := sm.Put(key, val); putErr != nil {
				t.Fatalf("failed to put %s: %v", key, putErr)
			}
		}
		if putErr := sm.Put("mirrors", mirrors); putErr != nil {
			t.Fatalf("failed to put mirrors: %v", putErr)
		}
		if putErr := sm.Put("mirrors_stopped", stoppedMirrors); putErr != nil {
			t.Fatalf("failed to put mirrors_stopped: %v", putErr)
		}
		if putErr := sm.Put("tablespace_dirs", map[int32][]string{}); putErr != nil {
			t.Fatalf("failed to put tablespace_dirs: %v", putErr)
		}
	}

	stateFileExists := func(t *testing.T) bool {
		t.Helper()
		path, err := greenplum.GetMirrorDeleteStateFilepath()
		if err != nil {
			t.Fatalf("GetMirrorDeleteStateFilepath: %v", err)
		}
		_, statErr := os.Stat(path)
		return statErr == nil
	}

	_, mirrors := newTestGpArrayForMirrors()

	// catalog-only path: catalog_updated=true, catalog_only=true.
	// This path skips directory deletion entirely and does not call DialAllAgents,
	// making it fully testable without a real cluster.
	t.Run("catalog-only path skips directory deletion and cleans state file", func(t *testing.T) {
		writeStateFile(t, true, true, true, false, mirrors, mirrors)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

		reply, err := hubServer.CleanDeleteMirrors(context.Background(), &idl.CleanDeleteMirrorsRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if reply == nil || reply.Message == "" {
			t.Fatalf("expected non-empty reply message, got: %v", reply)
		}
		if stateFileExists(t) {
			t.Error("expected state file to be removed after catalog-only recovery")
		}
	})

	// Pre-catalog path: --clean reads the state file, connects to agents, and attempts
	// mirror restart. Without a live agent the connection fails — verify:
	//   1. CleanDeleteMirrors returns an agent connection error (not "nothing to clean").
	//   2. The state file is preserved so the operator can retry with --clean.
	t.Run("pre-catalog path: state file retained and agent error returned when restart fails", func(t *testing.T) {
		writeStateFile(t, false, false, false, false, mirrors, mirrors)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		_, err := hubServer.CleanDeleteMirrors(context.Background(), &idl.CleanDeleteMirrorsRequest{})
		if err == nil {
			t.Fatal("expected connection error (no live agent), got nil")
		}
		if strings.Contains(err.Error(), constants.MirrorDeleteCleanOutputMsg) {
			t.Fatalf("expected agent connection error, got 'no previous operation found': %v", err)
		}
		// State file must still exist so a subsequent --clean can retry.
		if !stateFileExists(t) {
			t.Error("state file was deleted after failed --clean; expected it to be retained for retry")
		}
	})

	// Post-catalog path: catalog-only recovery does not call DialAllAgents and
	// succeeds without a live cluster. Verify the state file is removed on success.
	t.Run("post-catalog path: state file removed after successful recovery", func(t *testing.T) {
		writeStateFile(t, true, true, true, false, mirrors, mirrors)

		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		_, err := hubServer.CleanDeleteMirrors(context.Background(), &idl.CleanDeleteMirrorsRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if stateFileExists(t) {
			t.Error("state file was not removed after successful post-catalog recovery")
		}
	})
}

func TestCheckPrimaryLiveness(t *testing.T) {
	testhelper.SetupTestLogger()

	// Zero out the retry interval so tests complete without sleeping.
	hub.SetLivenessRetryIntervalForTest(0)
	defer hub.SetLivenessRetryIntervalForTest(5 * time.Second)

	t.Run("returns error when coordinator connection fails (no live cluster)", func(t *testing.T) {
		// Pass an empty coordinatorDataDir so verifyPrimaryConnectivity fails to open a
		// dispatcher connection — simulates an unreachable coordinator.
		err := hub.CheckPrimaryLivenessForTest(context.Background(), "", nil)
		if err == nil {
			t.Fatal("expected error when coordinator is unreachable, got nil")
		}
	})

	t.Run("context cancellation propagates before retry sleep", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel() // cancelled immediately

		err := hub.CheckPrimaryLivenessForTest(ctx, "", nil)
		if err == nil {
			t.Fatal("expected error on cancelled context, got nil")
		}
	})
}

func TestStopMirrorsIdempotent(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("already-stopped errors are swallowed", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().
			StopSegment(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("PID file /data/mirror0/postmaster.pid does not exist")).
			AnyTimes()

		seg := &idl.Segment{HostName: "sdw1", DataDirectory: "/data/mirror0"}
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{Hostname: "sdw1", AgentClient: sdw1},
		})

		err := hub.StopMirrorsIdempotent(hubServer, context.Background(), []*idl.Segment{seg})
		if err != nil {
			t.Fatalf("expected already-stopped error to be swallowed, got: %v", err)
		}
	})

	t.Run("genuine stop errors propagate", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().
			StopSegment(gomock.Any(), gomock.Any()).
			Return(nil, errors.New("permission denied")).
			AnyTimes()

		seg := &idl.Segment{HostName: "sdw1", DataDirectory: "/data/mirror0"}
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		hub.SetServerConns(hubServer, []*hub.Connection{
			{Hostname: "sdw1", AgentClient: sdw1},
		})

		err := hub.StopMirrorsIdempotent(hubServer, context.Background(), []*idl.Segment{seg})
		if err == nil {
			t.Fatal("expected genuine error to propagate")
		}
	})

	t.Run("empty segment list returns nil", func(t *testing.T) {
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		err := hub.StopMirrorsIdempotent(hubServer, context.Background(), []*idl.Segment{})
		if err != nil {
			t.Fatalf("expected nil for empty segment list, got: %v", err)
		}
	})
}
