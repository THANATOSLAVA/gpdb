package hub

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	grpcStatus "google.golang.org/grpc/status"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	platformVar    = platform.GetPlatform()
	newAgentClient = idl.NewAgentClient
)

type Server struct {
	*gpservice_config.Config
	Conns      []*Connection
	mutex      sync.Mutex
	grpcServer *grpc.Server
	listener   net.Listener
	finish     chan struct{}
	// Lock to protect `taskRegistryList`
	taskMutexRWLock sync.RWMutex
	// `taskRegistryList` maintains the scheduled task list,
	// with key as task name and value is task related metadata.
	taskRegistryList map[string]*TaskDescriptor
	// `instantTaskRunList` maintains the instant task execution list,
	// with key as task name and value is task related metadata.
	// This will be used to close/terminate as part of cleanup if client is interrupted.
	instantTaskRunList map[string]*TaskDescriptor
	// `taskStateManager` holds the task state manager object which is responsible
	// to persist the task metadata and its execution history.
	taskStateManager *program.StateManager
}

type Connection struct {
	Conn        *grpc.ClientConn
	AgentClient idl.AgentClient
	Hostname    string
}

func New(conf *gpservice_config.Config) *Server {
	h := &Server{
		Config:             conf,
		finish:             make(chan struct{}, 1),
		taskRegistryList:   make(map[string]*TaskDescriptor),
		instantTaskRunList: make(map[string]*TaskDescriptor),
	}
	return h
}

func (s *Server) Start() error {
	listener, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", s.HubPort)) // TODO: make this "hostname:port" so it can be started from somewhere other than the coordinator host
	if err != nil {
		return fmt.Errorf("could not listen on port %d: %w", s.HubPort, err)
	}

	interceptor := func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp interface{}, err error) {
		// handle stuff here if needed
		return handler(ctx, req)
	}

	var grpcServer *grpc.Server
	credentials, err := s.Credentials.LoadServerCredentials()
	if err != nil {
		return err
	}
	grpcServer = grpc.NewServer(
		grpc.Creds(credentials),
		grpc.UnaryInterceptor(interceptor),
	)

	s.mutex.Lock()
	s.grpcServer = grpcServer
	s.listener = listener
	s.mutex.Unlock()

	healthcheck := health.NewServer()
	healthgrpc.RegisterHealthServer(grpcServer, healthcheck)

	idl.RegisterHubServer(grpcServer, s)
	reflection.Register(grpcServer)

	wg := sync.WaitGroup{}
	wg.Add(1)
	go func() {
		<-s.finish
		gplog.Info("Received stop command, attempting graceful shutdown")
		s.grpcServer.GracefulStop()
		gplog.Info("gRPC server has shut down")
		wg.Done()
	}()

	// populate the task states if the tasks are scheduled
	stateManagerInitialised, err := s.LoadPersistedTaskConfiguration()
	if stateManagerInitialised {
		defer func() {
			// Check if state manager is still set, it will be nil when all tasks are deleted via --delete-all.
			// and set to nil. Without this check, attempting to close a nil state manager
			// causes a panic during shutdown.

			if s.taskStateManager != nil {
				_ = s.taskStateManager.Close()
			}
		}()
	}
	if err != nil {
		return err
	}

	err = grpcServer.Serve(listener)
	if err != nil {
		return fmt.Errorf("failed to serve: %w", err)
	}
	wg.Wait()
	return nil
}

func (s *Server) Stop(ctx context.Context, in *idl.StopHubRequest) (*idl.StopHubReply, error) {
	err := platformVar.DisableHubService(s.ServiceName)
	if err != nil {
		return nil, err
	}
	s.Shutdown()
	return &idl.StopHubReply{}, nil
}

func (s *Server) Shutdown() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if s.grpcServer != nil {
		s.finish <- struct{}{}
	}
}

func (s *Server) StartAgents(ctx context.Context, in *idl.StartAgentsRequest) (*idl.StartAgentsReply, error) {
	err := s.StartAllAgents()
	if err != nil {
		return &idl.StartAgentsReply{}, err
	}

	// Make sure service has started
	err = s.DialAllAgents()
	if err != nil {
		return &idl.StartAgentsReply{}, err
	}

	err = s.CheckAgentHealth()
	if err != nil {
		return &idl.StartAgentsReply{}, err
	}

	return &idl.StartAgentsReply{}, nil
}

func (s *Server) StartAllAgents() error {
	_, err := remote.ExecuteRemoteCmd(s.Hostnames, strings.Join(platformVar.GetStartAgentCommandString(s.ServiceName), " "))
	if err != nil {
		return fmt.Errorf("could not start agents: %w", err)
	}

	return nil
}
func (s *Server) GetAgentClientConnection(hostname string, opts ...grpc.DialOption) (*Connection, error) {
	credentials, err := s.Credentials.LoadClientCredentials()
	if err != nil {
		return nil, err
	}
	opts = append(opts, grpc.WithTransportCredentials(credentials))
	address := net.JoinHostPort(hostname, strconv.Itoa(s.AgentPort))
	conn, err := grpc.NewClient(address, opts...)
	if err != nil {
		return nil, err
	}
	agentClient := newAgentClient(conn)
	agConn := &Connection{Conn: conn, AgentClient: agentClient, Hostname: hostname}
	return agConn, nil
}

func (s *Server) PopulateConnections(opts ...grpc.DialOption) error {
	var connectionList []*Connection
	for _, host := range s.Hostnames {
		conn, err := s.GetAgentClientConnection(host, opts...)
		if err != nil {
			return err
		}

		connectionList = append(connectionList, conn)
	}
	s.Conns = connectionList
	return nil
}

func (s *Server) DialAllAgents(opts ...grpc.DialOption) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.Conns = []*Connection{}
	err := s.PopulateConnections()
	if err != nil {
		return err
	}

	// update hostname in the connection with actual hostname
	for i, conn := range s.Conns {

		// do health check to make sure the agent is running
		err := utils.CheckGRPCServerHealth(conn.Conn)
		if err != nil {
			return err
		}

		resp, err := conn.AgentClient.GetHostName(context.Background(), &idl.GetHostNameRequest{})
		if err != nil {
			return fmt.Errorf("failed to get hostname for address %s: %w", conn.Hostname, err)
		}
		s.Conns[i].Hostname = resp.Hostname
	}

	return nil
}

/*
Health check is not needed during gpservice stop,

	This function dials all Agents without doing a health check.
*/
func (s *Server) DialAllAgentsWithoutHealthCheck(opts ...grpc.DialOption) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.Conns = []*Connection{}
	err := s.PopulateConnections()
	if err != nil {
		return err
	}

	// update hostname in the connection with actual hostname
	for i, conn := range s.Conns {
		resp, err := conn.AgentClient.GetHostName(context.Background(), &idl.GetHostNameRequest{})
		if err != nil {
			return fmt.Errorf("failed to get hostname for address %s: %w", conn.Hostname, err)
		}
		s.Conns[i].Hostname = resp.Hostname
	}

	return nil
}

func (s *Server) IsAgentInitialised(ctx context.Context, in *idl.IsAgentInitialisedRequest) (*idl.IsAgentInitialisedResponse, error) {
	gplog.Debug("Starting to check if the agent service is initialised for hosts %+v", in.Hosts)
	err := s.DialAllAgents()
	if err != nil {
		return &idl.IsAgentInitialisedResponse{}, err
	}

	agentHostnames := []string{}
	for _, conn := range s.Conns {
		agentHostnames = append(agentHostnames, conn.Hostname)
	}
	gplog.Debug("List of hosts where the agent service is initialised: %+v", agentHostnames)

	var hostNotFoundList []string
	for _, host := range in.Hosts {
		if !slices.Contains(agentHostnames, host) {
			hostNotFoundList = append(hostNotFoundList, host)
		}
	}

	if len(hostNotFoundList) > 0 {
		return &idl.IsAgentInitialisedResponse{}, fmt.Errorf("agent service not initialised for host(s) %+v", hostNotFoundList)
	}

	return &idl.IsAgentInitialisedResponse{}, nil
}

func (s *Server) ReportAgentHealth(ctx context.Context, in *idl.ReportAgentHealthRequest) (*idl.ReportAgentHealthResponse, error) {
	err := s.CheckAgentHealth()
	if err != nil {
		return &idl.ReportAgentHealthResponse{}, err
	}

	return &idl.ReportAgentHealthResponse{}, nil
}

func (s *Server) CheckAgentHealth() error {
	var err error

	err = s.DialAllAgents()
	if err != nil {
		return err
	}

	for _, conn := range s.Conns {
		healthErr := utils.CheckGRPCServerHealth(conn.Conn)
		if healthErr != nil {
			err = errors.Join(err, healthErr)
		}
	}

	return err
}

func (s *Server) StopAgents(ctx context.Context, in *idl.StopAgentsRequest) (*idl.StopAgentsReply, error) {
	request := func(conn *Connection) error {
		_, err := conn.AgentClient.Stop(context.Background(), &idl.StopAgentRequest{})
		if err == nil { // no error -> didn't stop
			return fmt.Errorf("failed to stop agent on host %s", conn.Hostname)
		}

		errStatus := grpcStatus.Convert(err)
		if errStatus.Code() != codes.Unavailable {
			return fmt.Errorf("failed to stop agent on host %s: %w", conn.Hostname, err)
		}

		return nil
	}

	err := s.DialAllAgentsWithoutHealthCheck()
	if err != nil {
		return &idl.StopAgentsReply{}, err
	}

	err = ExecuteRPC(s.Conns, request)
	s.Conns = nil

	return &idl.StopAgentsReply{}, err
}

func (s *Server) StatusAgents(ctx context.Context, in *idl.StatusAgentsRequest) (*idl.StatusAgentsReply, error) {
	err := s.PopulateConnections()
	if err != nil {
		return &idl.StatusAgentsReply{}, err
	}

	statusChan := make(chan *idl.ServiceStatus, len(s.Conns))

	request := func(conn *Connection) error {
		status, err := conn.AgentClient.Status(context.Background(), &idl.StatusAgentRequest{})
		if err != nil {
			if utils.IsGrpcServerUnavailableErr(err) {
				gplog.Debug("error getting agent status for host:%s, Error:%v", conn.Hostname, err)
				s := idl.ServiceStatus{
					Role:   "Agent",
					Host:   conn.Hostname,
					Status: "Unknown",
					Uptime: "Unknown",
				}
				statusChan <- &s
				return nil
			}
			return fmt.Errorf("failed to get agent status: %w", utils.FormatGrpcError(err))
		}
		s := idl.ServiceStatus{
			Role:   "Agent",
			Host:   status.Hostname,
			Status: status.Status,
			Uptime: status.Uptime,
			Pid:    status.Pid,
		}
		statusChan <- &s

		return nil
	}

	err = ExecuteRPC(s.Conns, request)
	if err != nil {
		return &idl.StatusAgentsReply{}, err
	}
	close(statusChan)

	statuses := make([]*idl.ServiceStatus, 0)
	for status := range statusChan {
		statuses = append(statuses, status)
	}

	return &idl.StatusAgentsReply{Statuses: statuses}, err
}

func ExecuteRPC(agentConns []*Connection, executeRequest func(conn *Connection) error) error {
	var wg sync.WaitGroup
	errs := make(chan error, len(agentConns))

	for _, conn := range agentConns {
		conn := conn
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := executeRequest(conn)
			if err != nil {
				errs <- fmt.Errorf("host %s: %w", conn.Hostname, err)
			}
		}()
	}

	wg.Wait()
	close(errs)

	var err error
	for e := range errs {
		err = errors.Join(err, e)
	}

	return err
}

// LoadPersistedTaskConfiguration loads the persisted task configuration from a file.
// It initializes the task state manager and updates the task registry list with the
// task configurations. If the task configuration file does not exist or is not readable,
// it returns without error.
func (s *Server) LoadPersistedTaskConfiguration() (bool, error) {
	var stateManagerInitialised bool

	// return if there are not tasks scheduled
	configFilePath, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return false, err
	}

	if !utils.System.FileExistsAndIsReadable(configFilePath) {
		return stateManagerInitialised, nil
	}

	tasks, err := task_utils.GetTaskConfigurationMapList(configFilePath)
	if err != nil {
		return stateManagerInitialised, err
	}

	sm, err := program.NewStateManager(constants.GpserviceTaskStateFile, false)
	if err != nil {
		return stateManagerInitialised, err
	}

	s.SetTaskStateManager(sm)
	stateManagerInitialised = true

	var scheduledTaskList []string
	for taskName, task := range tasks {
		taskArg := NewTaskDescriptor()
		err = s.taskStateManager.GetObject(taskName, &taskArg)
		if err != nil {
			gplog.Warn("Failed to get the state for task %s: %v", taskName, err)
		}

		// we are pausing the tasks here as we will reschedule them
		// using the ResumeTasksHandler
		if taskArg.ScheduleState == task_utils.SCHEDULED {
			taskArg.ScheduleState = task_utils.PAUSED
			scheduledTaskList = append(scheduledTaskList, taskName)
		}

		// if the task was in running state, we do not know its
		// execution status as it is no longer under hub's control
		// due to the restart. In such cases, set the state to NA
		latestInstance := GetLatestStatusInstance(taskArg)
		if latestInstance.CompleteStatus == task_utils.RUNNING {
			switch {
			case latestInstance.PreHook.Status == task_utils.RUNNING:
				latestInstance.PreHook.Status = task_utils.NA
			case latestInstance.GpCmd.Status == task_utils.RUNNING:
				latestInstance.GpCmd.Status = task_utils.NA
			default:
				latestInstance.PostHook.Status = task_utils.NA
			}

			latestInstance.CompleteStatus = task_utils.NA

			taskExecutionHistory := NewTaskExecutionHistory()
			taskExecutionHistory.RunID = GetNextRunID(taskArg)
			AppendStatusToTaskExecutionHistory(taskArg.TaskCmdStatus, taskExecutionHistory)
		}

		taskArg.TaskConfigOptions = task
		err = s.AddTaskToTaskRegistryList(taskName, taskArg)
		if err != nil {
			return stateManagerInitialised, err
		}
	}

	_, err = s.ResumeTasksHandler(scheduledTaskList, true)
	if err != nil {
		return stateManagerInitialised, err
	}

	return stateManagerInitialised, nil
}

func SetPlatform(p platform.Platform) {
	platformVar = p
}

func ResetPlatform() {
	platformVar = platform.GetPlatform()
}

func SetNewAgentClient(customFunc func(cc *grpc.ClientConn) idl.AgentClient) {
	newAgentClient = customFunc
}

func ResetNewAgentClient() {
	newAgentClient = idl.NewAgentClient
}
