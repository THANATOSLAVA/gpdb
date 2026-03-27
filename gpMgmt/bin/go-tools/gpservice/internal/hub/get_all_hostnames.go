package hub

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
	"google.golang.org/grpc"
)

type RpcReply struct {
	hostname, address string
}

var GetConnectionOnHostList = GetConnectionOnHostListFn

func GetConnectionOnHostListFn(opts []grpc.DialOption, agentPort int, hostList []string) (map[string]idl.AgentClient, error) {
	addressConnectionMap := make(map[string]idl.AgentClient)

	for _, address := range hostList {
		if _, ok := addressConnectionMap[address]; !ok {
			addressUrl := net.JoinHostPort(address, strconv.Itoa(agentPort))
			conn, err := grpc.NewClient(addressUrl, opts...)
			if err != nil {
				return nil, fmt.Errorf("could not connect to agent on host %s: %w", addressUrl, err)
			}

			addressConnectionMap[address] = idl.NewAgentClient(conn)
		}
	}

	return addressConnectionMap, nil
}

// ConnectHostList connects to given hostlist on the agent port, returns map of agent-address and connection
// if fails, returns error.
func (s *Server) ConnectHostList(hostList []string) (map[string]idl.AgentClient, error) {
	var opts []grpc.DialOption
	credentials, err := s.Credentials.LoadClientCredentials()
	if err != nil {
		return nil, err
	}
	opts = append(opts, grpc.WithTransportCredentials(credentials))

	return GetConnectionOnHostList(opts, s.AgentPort, hostList)
}
func (s *Server) GetAllHostNames(ctx context.Context, request *idl.GetAllHostNamesRequest) (*idl.GetAllHostNamesReply, error) {
	gplog.Debug("Starting with rpc GetAllHostNames")
	addressConnectionMap, err := s.ConnectHostList(request.HostList)
	if err != nil {
		return nil, err
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(addressConnectionMap))
	replies := make(chan RpcReply, len(addressConnectionMap))
	for address, conn := range addressConnectionMap {
		wg.Add(1)

		go func(addr string, connection idl.AgentClient, ctx context.Context) {
			defer wg.Done()
			request := idl.GetHostNameRequest{}
			reply, err := connection.GetHostName(ctx, &request)
			if err != nil {
				errs <- utils.LogAndReturnError(fmt.Errorf("getting hostname for %s failed with error: %w", addr, err))
				return
			}

			result := new(RpcReply)
			result.address = addr
			result.hostname = reply.Hostname
			replies <- *result
		}(address, conn, ctx)
	}
	wg.Wait()
	close(replies)
	close(errs)

	// Check for errors
	if len(errs) > 0 {
		for e := range errs {
			err = e
			break
		}
		return &idl.GetAllHostNamesReply{}, err
	}

	// Extract replies and populate reply
	hostNameMap := make(map[string]string)
	for reply := range replies {
		hostNameMap[reply.address] = reply.hostname
	}

	return &idl.GetAllHostNamesReply{HostNameMap: hostNameMap}, nil
}
