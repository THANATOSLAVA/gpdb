package cluster

import (
	"crypto/tls"
	"encoding/json"
	"github.com/google/uuid"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"go.etcd.io/etcd/client/pkg/v3/transport"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"google.golang.org/grpc"
	"os"
	"time"
)

var _ SessionHandler = (*InstanceAutoRegistry)(nil)

type Instance struct {
	Id             string
	ClusterId      string
	Etcd           *v3.Client
	Path           Path
	ConfigInformer *ConfigInformer
	Session        *AutoReconnectSession
}

func (instance *Instance) Destroy() {
	log.Infof("[cluster event] instance leaves, instance id:%s, cluster:%s", instance.Id, instance.ClusterId)
	// when session is closed, the lease is revoked too, so the key created with lease will be deleted automatically, e.g. instance,
	// so we don't need to delete them manually
	if session := instance.Session; session != nil {
		session.Close()
	}
	if instance.Etcd != nil {
		if err := instance.Etcd.Close(); err != nil {
			log.Errorf("error close instance etcd, err:%v", err)
		}
	}
}

// NewInstance will create a cluster instance according to ClusterConfig. It has the following steps:
// 1. generate instance id, it's unique among the cluster
// 2. init etcd client which is used to communicate with etcd server
// 3. create a ConfigInformer which is used to query cluster level config
// 4. create a session associated with current instance to keepalive with etcd server
// 5. register instance entity to etcd, so this instance can be discovered by other instances
// 6. register Destroy() to gpss shutdown hook, so we can destroy instance immediately when gpss is shutdown gracefully
func NewInstance(config *common.ClusterConfig, customHandlers ...SessionHandler) (instance *Instance, err error) {
	if log == nil {
		log = gpss.Glogger
	}
	id := generateInstanceId()
	instance = &Instance{
		Id:        id,
		ClusterId: config.Id,
		Path:      Path{ClusterId: config.Id},
	}
	// init etcd client
	log.Infof("init instance, instance id:%s, cluster id:%s", id, instance.ClusterId)
	if instance.Etcd, err = initEtcdClient(config.Etcd); err != nil {
		log.Errorf("error init etcd client, config:%v, err:%v", config, err)
		return nil, err
	}

	// init cluster config informer
	log.Infof("[cluster event] instance joins, instance id:%s, cluster:%s", id, instance.ClusterId)
	if instance.ConfigInformer, err = NewConfigInformer(instance.Etcd, instance.Path); err != nil {
		return nil, err
	}

	// init session handlers
	instanceAutoRegistry := NewInstanceAutoRegistry(id, instance.Path)
	coordinator := NewCoordinator(id, instance.Path, instance.ConfigInformer, instance.Etcd)

	sessionTimeout := instance.ConfigInformer.GetIntConfig(ConfigSessionTimeout)
	log.Infof("create session with timeout: %ds", sessionTimeout)

	var allHandlers []SessionHandler
	allHandlers = append(allHandlers, instanceAutoRegistry, coordinator)
	allHandlers = append(allHandlers, customHandlers...)
	session := NewAutoReconnectSession(instance.Etcd, sessionTimeout, allHandlers...)

	instance.Session = session
	gpss.AddShutdownHook(func() {
		instance.Destroy()
	})
	return
}

func initEtcdClient(config *common.EtcdConfig) (client *v3.Client, err error) {
	if config == nil {
		config = common.DefaultEtcdConfig()
		log.Infof("config Cluster.Etcd is missing, use default etcd config:%+v", *config)
	}

	var tlsConfig *tls.Config
	if certificate := config.Certificate; certificate != nil {
		tlsInfo := transport.TLSInfo{
			CertFile:      certificate.CertFile,
			KeyFile:       certificate.KeyFile,
			TrustedCAFile: certificate.CAFile,
		}
		if tlsConfig, err = tlsInfo.ClientConfig(); err != nil {
			return nil, err
		}
	}

	client, err = v3.New(v3.Config{
		Endpoints:   config.Endpoints,
		DialTimeout: time.Duration(config.DialTimeout * int(time.Second)),
		DialOptions: []grpc.DialOption{
			grpc.WithBlock(), // block until the underlying connection is up
		},
		Username: config.UserName,
		Password: config.Password,
		TLS:      tlsConfig,
	})
	return
}

// generateInstanceId generates an instance id for current gpss
func generateInstanceId() string {
	if InsideKubernetesCluster() {
		// if current gpss is running inside a kubernetes cluster, we can just use pod id as its instance id
		return os.Getenv("HOSTNAME")
	}
	return uuid.NewString()
}

// InstanceAutoRegistry is a session handler which will put instance to etcd when session is connected
type InstanceAutoRegistry struct {
	instanceId string
	path       Path
}

func NewInstanceAutoRegistry(id string, path Path) *InstanceAutoRegistry {
	return &InstanceAutoRegistry{instanceId: id, path: path}
}

func (registry *InstanceAutoRegistry) Connected(session *concurrency.Session) error {
	etcd := session.Client()
	//TODO fill instance host and port in next pull request
	entity := InstanceEntity{Id: registry.instanceId}
	entityBytes, err := json.Marshal(entity)
	if err != nil {
		log.Errorf("error serialize instance entity to json, err:%v", err)
		return err
	}
	// put instance with session's lease
	log.Infof("put instance, instance:%s, lease: %v", entity, session.Lease())
	if _, err := etcd.Put(etcd.Ctx(), registry.path.Instance(registry.instanceId), string(entityBytes),
		v3.WithLease(session.Lease())); err != nil {
		log.Errorf("error put instance, err:%v", err)
		return err
	}
	return nil
}
