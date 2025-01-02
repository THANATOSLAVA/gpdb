package hub_test

import (
	"context"
	"errors"
	"net"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"golang.org/x/crypto/ssh"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func init() {
	exectest.RegisterMains()
}

// Enable exectest.NewCommand mocking.
func TestMain(m *testing.M) {
	os.Exit(exectest.Run(m))
}

func TestStartHub(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("successfully starts the hub server", func(t *testing.T) {
		hubConfig := testutils.CreateDummyServiceConfig(t)
		hubConfig.Hostnames = []string{"localhost"}
		hubConfig.HubPort = testutils.GetPort(t)
		hubServer := hub.New(hubConfig)

		errChan := make(chan error)
		go func() {
			errChan <- hubServer.Start()
		}()

	loop:
		for {
			select {
			case err := <-errChan:
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				break loop
			case <-time.After(1 * time.Second):
				t.Error("timeout waiting for hub server to start")
				break loop
			default:
				time.Sleep(100 * time.Millisecond)
				hubServer.Shutdown()
			}
		}
	})

	t.Run("fails to start the hub server if port is not free", func(t *testing.T) {
		hubConfig := testutils.CreateDummyServiceConfig(t)
		hubConfig.Hostnames = []string{"localhost"}

		port, cleanup := testutils.GetAndListenOnPort(t)
		defer cleanup()

		hubConfig.HubPort = port
		hubServer := hub.New(hubConfig)

		errChan := make(chan error, 1)
		go func() {
			errChan <- hubServer.Start()
		}()
		defer hubServer.Shutdown()

		var expectedErr *net.OpError
		select {
		case err := <-errChan:
			if !errors.As(err, &expectedErr) {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(1 * time.Second):
			t.Error("hub server started listening")
		}
	})

	t.Run("fails to start the hub server if not able to load the credentials", func(t *testing.T) {
		expected := errors.New("error")
		hubConfig := testutils.CreateDummyServiceConfig(t)
		hubConfig.Credentials = &testutils.MockCredentials{
			Err: expected,
		}
		hubServer := hub.New(hubConfig)

		errChan := make(chan error, 1)
		go func() {
			errChan <- hubServer.Start()
		}()
		defer hubServer.Shutdown()

		select {
		case err := <-errChan:
			if !errors.Is(err, expected) {
				t.Fatalf("want %#v, got %#v", expected, err)
			}
		case <-time.After(1 * time.Second):
			t.Fatalf("failed to raise error if load credential fail")
		}
	})
}

func TestStartAgents(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("successfully starts the agents from hub", func(t *testing.T) {
		t.Skip()
		hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().GetHostName(gomock.Any(), gomock.Any()).Return(&idl.GetHostNameReply{Hostname: "sdw1"}, nil).Times(2)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().GetHostName(gomock.Any(), gomock.Any()).Return(&idl.GetHostNameReply{Hostname: "sdw2"}, nil).Times(2)

		hubServer.Hostnames = []string{"sdw1", "sdw2"}
		hubServer.Conns = []*hub.Connection{}

		mockConns := make(map[string]*ssh.Client)
		for _, host := range hubServer.Hostnames {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHSuccess(""))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		_, err := hubServer.StartAgents(context.Background(), &idl.StartAgentsRequest{})
		if err != nil {
			t.Fatalf("unexepected error: %v", err)
		}
	})
}

func TestDialAllAgents(t *testing.T) {
	testhelper.SetupTestLogger()
	hubConfig := testutils.CreateDummyServiceConfig(t)

	t.Run("successfully establishes connections to agent hosts", func(t *testing.T) {
		hubServer := hub.New(hubConfig)

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			mockClient := mock_idl.NewMockAgentClient(ctrl)
			mockClient.EXPECT().GetHostName(
				gomock.Any(),
				gomock.Any(),
			).Return(&idl.GetHostNameReply{
				Hostname: host,
			}, nil).AnyTimes()

			return mockClient
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		err := hubServer.DialAllAgents()
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}

		connectedHosts := []string{}
		for _, conn := range hubServer.Conns {
			connectedHosts = append(connectedHosts, conn.Hostname)
		}
		sort.Strings(connectedHosts)

		expectedHosts := hubConfig.Hostnames
		if !reflect.DeepEqual(connectedHosts, expectedHosts) {
			t.Fatalf("got %+v, want %+v", connectedHosts, expectedHosts)
		}
	})

	t.Run("errors out when connection to agent hosts fail", func(t *testing.T) {
		hubServer := hub.New(hubConfig)

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		err := hubServer.DialAllAgents(grpc.WithCredentialsBundle(insecure.NewBundle()))
		expectedErr := "failed to get hostname for address sdw1"
		if !strings.HasPrefix(err.Error(), expectedErr) {
			t.Fatalf("got %s, want %s", err.Error(), expectedErr)
		}
	})
}

func TestStatusAgents(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("gets the status from the agent hosts", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().Status(
			gomock.Any(),
			&idl.StatusAgentRequest{},
			gomock.Any(),
		).Return(&idl.StatusAgentReply{
			Status:   "running",
			Uptime:   "5H",
			Pid:      123,
			Hostname: "sdw1",
		}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().Status(
			gomock.Any(),
			&idl.StatusAgentRequest{},
			gomock.Any(),
		).Return(&idl.StatusAgentReply{
			Status:   "running",
			Uptime:   "2H",
			Pid:      456,
			Hostname: "sdw2",
		}, nil)

		hubServer.Hostnames = []string{"sdw1", "sdw2"}

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		result, err := hubServer.StatusAgents(context.Background(), &idl.StatusAgentsRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := &idl.StatusAgentsReply{
			Statuses: []*idl.ServiceStatus{
				{Role: "Agent", Host: "sdw2", Status: "running", Uptime: "2H", Pid: 456},
				{Role: "Agent", Host: "sdw1", Status: "running", Uptime: "5H", Pid: 123},
			},
		}
		sort.Slice(result.Statuses, func(i, j int) bool {
			return result.Statuses[i].Pid > result.Statuses[j].Pid
		})
		if !reflect.DeepEqual(result, expected) {
			t.Fatalf("got %+v, want %+v", result, expected)
		}
	})

	t.Run("errors out when not able to get the status from one of the hosts", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().Status(
			gomock.Any(),
			&idl.StatusAgentRequest{},
			gomock.Any(),
		).Return(&idl.StatusAgentReply{
			Status: "running",
			Uptime: "5H",
			Pid:    123,
		}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().Status(
			gomock.Any(),
			&idl.StatusAgentRequest{},
			gomock.Any(),
		).Return(&idl.StatusAgentReply{
			Status: "running",
			Uptime: "2H",
			Pid:    456,
		}, errors.New("error"))

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		status := grpc_health_v1.HealthCheckResponse_SERVING
		utils.SetNewHealthClient(testutils.NewMockHealthClient(status, nil))
		defer utils.ResetNewHealthClient()

		_, err := hubServer.StatusAgents(context.Background(), &idl.StatusAgentsRequest{})
		expectedErr := "host sdw2: failed to get agent status"
		if err == nil || !strings.Contains(err.Error(), expectedErr) {
			t.Fatalf("got %v, want %v", err, expectedErr)
		}
	})
}

func TestStopAgents(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("successfully stops all the agents", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().Stop(
			gomock.Any(),
			&idl.StopAgentRequest{},
			gomock.Any(),
		).Return(&idl.StopAgentReply{}, status.Errorf(codes.Unavailable, ""))
		sdw1.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw1"}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().Stop(
			gomock.Any(),
			&idl.StopAgentRequest{},
			gomock.Any(),
		).Return(&idl.StopAgentReply{}, status.Errorf(codes.Unavailable, ""))
		sdw2.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw2"}, nil)

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		_, err := hubServer.StopAgents(context.Background(), &idl.StopAgentsRequest{})
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}
	})

	t.Run("errors out when not able to stop the agents", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().Stop(
			gomock.Any(),
			&idl.StopAgentRequest{},
			gomock.Any(),
		).Return(&idl.StopAgentReply{}, status.Errorf(codes.Unavailable, ""))
		sdw1.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw1"}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().Stop(
			gomock.Any(),
			&idl.StopAgentRequest{},
			gomock.Any(),
		).Return(&idl.StopAgentReply{}, errors.New("error"))
		sdw2.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw2"}, nil)
		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		_, err := hubServer.StopAgents(context.Background(), &idl.StopAgentsRequest{})
		expectedErr := "failed to stop agent on host sdw2: error"
		if !strings.Contains(err.Error(), expectedErr) {
			t.Fatalf("got %v, want %v", err, expectedErr)
		}
	})
}

func TestIsAgentInitialised(t *testing.T) {
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
	t.Run("returns error when agents are not initialised for some of the hosts", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw1"}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw2"}, nil)

		sdw3 := mock_idl.NewMockAgentClient(ctrl)

		cdwAg := mock_idl.NewMockAgentClient(ctrl)
		cdwAg.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "cdw"}, nil)

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2
		mockAgentClientMap["cdw"] = cdwAg

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		status := grpc_health_v1.HealthCheckResponse_SERVING
		utils.SetNewHealthClient(testutils.NewMockHealthClient(status, nil))
		defer utils.ResetNewHealthClient()

		hub.GetConnectionOnHostList = func(opts []grpc.DialOption, agentPort int, hostList []string) (map[string]idl.AgentClient, error) {
			return map[string]idl.AgentClient{"sdw1": sdw1, "cdw": cdwAg, "sdw3": sdw3}, nil
		}
		hubServer.Hostnames = []string{"sdw1", "sdw2", "cdw"}
		_, err := hubServer.IsAgentInitialised(context.Background(), &idl.IsAgentInitialisedRequest{Hosts: []string{"cdw", "sdw1", "sdw3"}})

		expectedErrString := "agent service not initialised for host(s) [sdw3]"
		if err.Error() != expectedErrString {
			t.Fatalf("got %v, want %s", err, expectedErrString)
		}

		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Starting to check if the agent service is initialised for hosts \[cdw sdw1 sdw3\]`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-List of hosts where the agent service is initialised: \[sdw1 sdw2 cdw\]`)
	})

	t.Run("returns no error when agents are initialised on the given hosts", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		sdw1 := mock_idl.NewMockAgentClient(ctrl)
		sdw1.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw1"}, nil)

		sdw2 := mock_idl.NewMockAgentClient(ctrl)
		sdw2.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw2"}, nil)

		sdw3 := mock_idl.NewMockAgentClient(ctrl)
		sdw3.EXPECT().GetHostName(gomock.Any(), &idl.GetHostNameRequest{}).Return(&idl.GetHostNameReply{Hostname: "sdw3"}, nil)

		mockAgentClientMap := make(map[string]*mock_idl.MockAgentClient)
		mockAgentClientMap["sdw1"] = sdw1
		mockAgentClientMap["sdw2"] = sdw2
		mockAgentClientMap["sdw3"] = sdw3

		hub.SetNewAgentClient(func(cc *grpc.ClientConn) idl.AgentClient {
			host, _, _ := net.SplitHostPort(cc.Target())
			return mockAgentClientMap[host]
		})
		defer hub.ResetNewAgentClient()

		utils.SetNewHealthClient(testutils.NewMockHealthClient(grpc_health_v1.HealthCheckResponse_SERVING, nil))
		defer utils.ResetNewHealthClient()

		hubServer.Hostnames = []string{"sdw1", "sdw2", "sdw3"}
		hub.GetConnectionOnHostList = func(opts []grpc.DialOption, agentPort int, hostList []string) (map[string]idl.AgentClient, error) {
			return map[string]idl.AgentClient{"sdw1": sdw1, "sdw2": sdw2, "sdw3": sdw3}, nil
		}

		_, err := hubServer.IsAgentInitialised(context.Background(), &idl.IsAgentInitialisedRequest{Hosts: []string{"sdw1", "sdw2"}})
		if err != nil {
			t.Fatalf("unexepected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Starting to check if the agent service is initialised for hosts \[sdw1 sdw2\]`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-List of hosts where the agent service is initialised: \[sdw1 sdw2 sdw3\]`)
	})
}
