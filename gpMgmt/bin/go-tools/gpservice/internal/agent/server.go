package agent

import (
	"context"
	"fmt"
	"net"
	"os"
	"sync"

	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"google.golang.org/grpc"
)

var (
	platformVar = platform.GetPlatform()
)

type Config struct {
	Port        int
	ServiceName string
	GpHome      string
	LogDir      string
	Credentials utils.Credentials
}

type Server struct {
	*Config

	mutex      sync.Mutex
	grpcServer *grpc.Server
	listener   net.Listener
}

func New(conf Config) *Server {
	return &Server{
		Config: &conf,
	}
}

func (s *Server) Stop(ctx context.Context, in *idl.StopAgentRequest) (*idl.StopAgentReply, error) {
	err := platformVar.DisableAgentService(s.ServiceName)
	if err != nil {
		return nil, err
	}
	s.Shutdown()
	return &idl.StopAgentReply{}, nil
}

func (s *Server) Start() error {
	// Listen on all IPv4 and IPv6 interfaces. [::] is dual-stack and accepts both.
	listener, err := net.Listen("tcp", fmt.Sprintf("[::]:%d", s.Port))
	if err != nil {
		return fmt.Errorf("could not listen on port %d: %w", s.Port, err)
	}

	interceptor := func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		// handle stuff here if needed
		return handler(ctx, req)
	}

	credentials, err := s.Credentials.LoadServerCredentials()
	if err != nil {
		_ = listener.Close()
		return err
	}

	grpcServer := grpc.NewServer(
		grpc.Creds(credentials),
		grpc.UnaryInterceptor(interceptor))

	healthcheck := health.NewServer()
	healthgrpc.RegisterHealthServer(grpcServer, healthcheck)

	s.mutex.Lock()
	s.grpcServer = grpcServer
	s.listener = listener
	s.mutex.Unlock()

	idl.RegisterAgentServer(grpcServer, s)
	reflection.Register(grpcServer)

	err = grpcServer.Serve(listener)
	if err != nil {
		return fmt.Errorf("failed to serve: %w", err)
	}

	return nil
}

func (s *Server) Shutdown() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.grpcServer != nil {
		s.grpcServer.Stop()
	}
}

func (s *Server) Status(ctx context.Context, in *idl.StatusAgentRequest) (*idl.StatusAgentReply, error) {
	status, err := s.GetStatus()
	if err != nil {
		return &idl.StatusAgentReply{}, utils.LogAndReturnError(fmt.Errorf("could not get agent status: %w", err))
	}
	hostname, err := os.Hostname()
	if err != nil {
		return nil, utils.LogAndReturnError(fmt.Errorf("error getting hostname:%v", err))
	}

	return &idl.StatusAgentReply{Status: status.Status, Uptime: status.Uptime, Pid: uint32(status.Pid), Hostname: hostname}, nil
}

func (s *Server) GetStatus() (*idl.ServiceStatus, error) {
	message, err := platformVar.GetServiceStatusMessage(fmt.Sprintf("%s_agent", s.ServiceName))
	if err != nil {
		return nil, err
	}

	status := platformVar.ParseServiceStatusMessage(message)

	return &status, nil
}

func SetPlatform(p platform.Platform) {
	platformVar = p
}

func ResetPlatform() {
	platformVar = platform.GetPlatform()
}
