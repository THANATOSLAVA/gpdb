package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var (
	_                      api.ClusterClient = (*ClientProxy)(nil)
	_inactiveClientTimeout                   = time.Minute
)

type RpcClient struct {
	client     api.ClusterClient
	connection *grpc.ClientConn
	activeTime time.Time
}

// ClientProxy is a proxy to send grpc requests between instances in the cluster,
// it will get target instance id from request, then proxy request to that instance.
// The underlying grpc clients are created lazily when they are first used.
type ClientProxy struct {
	mu      sync.Mutex
	closed  bool
	clients map[string]*RpcClient
	etcd    *v3.Client
	path    Path
}

func (c *ClientProxy) StartWorkerJob(ctx context.Context, req *api.StartWorkerJobRequest, opts ...grpc.CallOption) (*api.StartWorkerJobResponse, error) {
	var (
		client api.ClusterClient
		err    error
		empty  api.StartWorkerJobResponse
	)
	if client, err = c.client(ctx, req.TargetInstanceId); err != nil {
		return &empty, errors.Wrapf(err, "error create grpc client to instance:%s", req.TargetInstanceId)
	}
	return client.StartWorkerJob(ctx, req, opts...)
}

func (c *ClientProxy) ListWorkerJobs(ctx context.Context, req *api.ListWorkerJobsRequest, opts ...grpc.CallOption) (*api.ListWorkerJobsResponse, error) {
	var (
		client api.ClusterClient
		err    error
		empty  api.ListWorkerJobsResponse
	)
	if client, err = c.client(ctx, req.TargetInstanceId); err != nil {
		return &empty, errors.Wrapf(err, "error create grpc client to instance:%s", req.TargetInstanceId)
	}
	return client.ListWorkerJobs(ctx, req, opts...)
}

func (c *ClientProxy) RemoveWorkerJob(ctx context.Context, req *api.RemoveWorkerJobRequest, opts ...grpc.CallOption) (*api.RemoveWorkerJobResponse, error) {
	var (
		client api.ClusterClient
		err    error
		empty  api.RemoveWorkerJobResponse
	)
	if client, err = c.client(ctx, req.TargetInstanceId); err != nil {
		return &empty, errors.Wrapf(err, "error create grpc client to instance:%s", req.TargetInstanceId)
	}
	return client.RemoveWorkerJob(ctx, req, opts...)
}

func (c *ClientProxy) RemoveWorkerJobs(ctx context.Context, req *api.RemoveWorkerJobsRequest, opts ...grpc.CallOption) (*api.RemoveWorkerJobsResponse, error) {
	var (
		client api.ClusterClient
		err    error
		empty  api.RemoveWorkerJobsResponse
	)
	if client, err = c.client(ctx, req.TargetInstanceId); err != nil {
		return &empty, errors.Wrapf(err, "error create grpc client to instance:%s", req.TargetInstanceId)
	}
	return client.RemoveWorkerJobs(ctx, req, opts...)
}

// Close closes all underlying grpc connections
func (c *ClientProxy) Close() error {
	log.Infof("close client proxy")
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	for instanceId, client := range c.clients {
		log.Infof("close grpc client connection to instance: %s, reason: shutdown", instanceId)
		if err := client.connection.Close(); err != nil {
			log.Errorf("error close grpc connection, err:%v", err)
		}
		delete(c.clients, instanceId)
	}
	return nil
}

// client returns the grpc client to instanceId
// if the client is already created, then reuse it; otherwise we will create a new grpc client to instanceId
func (c *ClientProxy) client(ctx context.Context, instanceId string) (api.ClusterClient, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if rpcClient, ok := c.clients[instanceId]; ok {
		rpcClient.activeTime = time.Now()
		return rpcClient.client, nil
	}

	var (
		instance   InstanceEntity
		endpoint   string
		err        error
		conn       *grpc.ClientConn
		rpcClient  api.ClusterClient
		credential = grpc.WithTransportCredentials(insecure.NewCredentials())
	)

	if instance, err = c.queryInstance(ctx, instanceId); err != nil {
		return nil, err
	}

	endpoint = fmt.Sprintf("%v:%v", instance.Host, instance.ClusterPort)
	// it does not need any encryption or authentication because the rpc is inside cluster,
	// the instances trust each other
	if conn, err = grpc.Dial(endpoint, credential); err != nil {
		return nil, err
	}
	rpcClient = api.NewClusterClient(conn)
	c.clients[instanceId] = &RpcClient{
		client:     rpcClient,
		connection: conn,
		activeTime: time.Now(),
	}
	return rpcClient, nil
}

func (c *ClientProxy) queryInstance(ctx context.Context, instanceId string) (InstanceEntity, error) {
	var (
		instance InstanceEntity
		response *v3.GetResponse
		err      error
	)
	if response, err = c.etcd.Get(ctx, c.path.Instance(instanceId)); err != nil {
		return instance, err
	}
	if len(response.Kvs) == 0 {
		return instance, errors.Errorf("instance %s not found", instanceId)
	}
	if err = json.Unmarshal(response.Kvs[0].Value, &instance); err != nil {
		log.Errorf("error deserialize instance, key:%s, value:%s, error:%v", response.Kvs[0].Key, string(response.Kvs[0].Value), err)
		return instance, errors.Errorf("deserialize instance error, key:%s", response.Kvs[0].Key)
	}
	return instance, nil
}

func (c *ClientProxy) cleanInactiveClient() {
	for !c.isClosed() {
		time.Sleep(time.Second)
		c.tryCleanInactiveClient()
	}
}

func (c *ClientProxy) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// check inactive client every second asynchronously. If there are, clean them.
// Keep in mind that cleaning has nothing to do with connection failures,
// and everything to do with whether the spawned client has not been used for one minute.
func (c *ClientProxy) tryCleanInactiveClient() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clients := c.clients
	for instanceId, client := range clients {
		if time.Since(client.activeTime) < _inactiveClientTimeout {
			continue
		}
		log.Infof("close grpc client connection to instance: %s, reason: inactive", instanceId)
		if err := client.connection.Close(); err != nil {
			log.Errorf("error close grpc connection, err:%v", err)
		}
		delete(clients, instanceId)
	}
}

func NewClientProxy(etcd *v3.Client, path Path) *ClientProxy {
	proxy := &ClientProxy{
		etcd:    etcd,
		path:    path,
		clients: make(map[string]*RpcClient),
	}
	go proxy.cleanInactiveClient()
	return proxy
}
