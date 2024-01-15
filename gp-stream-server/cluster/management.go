package cluster

import (
	"context"
	"encoding/json"
	"time"

	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
)

var _ api.ClusterManagementServer = (*ManagementServer)(nil)
var _ api.ClusterManagementServer = (*DummyManagementServer)(nil)

const (
	_roleCoordinator = 0
	_roleWorker      = 1
)

type ManagementServer struct {
	etcd        *v3.Client
	path        Path
	coordinator *Coordinator
	startTime   time.Time
}

func (ms *ManagementServer) ListInstances(ctx context.Context, _ *api.ListInstanceRequest) (res *api.ListInstanceResponse, err error) {
	var (
		gr            *v3.GetResponse
		coordinatorId string
		role          int32
		instances     map[string]*api.Instance
	)

	// 1.query instances
	if gr, err = ms.etcd.Get(ctx, ms.path.Instances(), v3.WithPrefix()); err != nil {
		return nil, err
	}
	instances = make(map[string]*api.Instance)
	coordinatorId = ms.coordinator.CoordinatorId()
	for _, kv := range gr.Kvs {
		var instance InstanceEntity
		if err = json.Unmarshal(kv.Value, &instance); err != nil {
			log.Errorf("error deserialize instance, key:%s, error:%v", kv.Key, err)
			return nil, errors.Errorf("deserialize instance error, key:%s", kv.Key)
		}
		if instance.Id == coordinatorId {
			role = _roleCoordinator
		} else {
			role = _roleWorker
		}
		instances[instance.Id] = &api.Instance{
			Id:          instance.Id,
			ClusterId:   ms.path.ClusterId,
			Host:        instance.Host,
			Port:        instance.Port,
			GpfdistPort: instance.GpfdistPort,
			ClusterPort: instance.ClusterPort,
			DebugPort:   instance.DebugPort,
			Role:        role,
			Age:         int64(time.Now().Sub(ms.startTime).Seconds()),
			JobCount:    0,
		}
	}

	// 2.calculate job count
	if gr, err = ms.etcd.Get(ctx, ms.path.Jobs(), v3.WithPrefix()); err != nil {
		return nil, err
	}
	for _, kv := range gr.Kvs {
		var job JobEntity
		if err = json.Unmarshal(kv.Value, &job); err != nil {
			log.Errorf("error deserialize job, key:%s, error:%v", kv.Key, err)
			return nil, errors.Errorf("deserialize job error, key:%s", kv.Key)
		}
		// job has not been scheduled yet, ignore it
		if job.Schedule.Instance == "" {
			continue
		}
		if instance, ok := instances[job.Schedule.Instance]; ok {
			instance.JobCount++
		} else {
			// the job is running on an unknown instance...
			log.Warnf("job%s is running on an unknown instance: %s", &job, job.Schedule.Instance)
		}
	}

	// 3.materialize result
	res = &api.ListInstanceResponse{
		Instances: make([]*api.Instance, 0, len(instances)),
	}
	for _, instance := range instances {
		res.Instances = append(res.Instances, instance)
	}
	return res, nil
}

func NewManagementServer(etcd *v3.Client, path Path, coordinator *Coordinator) *ManagementServer {
	return &ManagementServer{
		etcd:        etcd,
		path:        path,
		coordinator: coordinator,
		startTime:   time.Now(),
	}
}

// DummyManagementServer is used in none cluster mode, it just throws error: not supported for none cluster mode
type DummyManagementServer struct {
}

func (d *DummyManagementServer) ListInstances(ctx context.Context, _ *api.ListInstanceRequest) (*api.ListInstanceResponse, error) {
	return nil, errors.New("list instance is only supported in cluster mode")
}

func NewDummyManagementServer() *DummyManagementServer {
	return &DummyManagementServer{}
}
