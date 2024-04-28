package cluster

import (
	"crypto/tls"
	"encoding/json"
	"net"
	"os"
	"time"

	"github.com/google/uuid"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"go.etcd.io/etcd/client/pkg/v3/transport"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"google.golang.org/grpc"
)

var _ SessionHandler = (*InstanceAutoRegistry)(nil)

type Instance struct {
	Id             string
	ClusterId      string
	Etcd           *v3.Client
	Path           Path
	ConfigInformer *ConfigInformer
	Session        *AutoReconnectSession
	Coordinator    *Coordinator

	// grpc clients to send grpc requests to other instances
	ClientProxy *ClientProxy
}

func (instance *Instance) Destroy() {
	log.Infof("[cluster event] instance leaves, instance id:%s, cluster:%s", instance.Id, instance.ClusterId)
	// when session is closed, the lease is revoked too, so the key created with lease will be deleted automatically, e.g. instance,
	// so we don't need to delete them manually
	log.Info("close instance session")
	if session := instance.Session; session != nil {
		session.Close()
	}
	// close etcd connection
	if instance.Etcd != nil {
		log.Info("close etcd connection")
		if err := instance.Etcd.Close(); err != nil {
			log.Errorf("error close instance etcd, err:%v", err)
		}
	}
	// close grpc clients
	if instance.ClientProxy != nil {
		log.Info("close cluster internal grpc connections")
		instance.ClientProxy.Close()
	}
}

// NewInstance will create a cluster instance according to ClusterConfig. It has the following steps:
// 1. generate instance id, it's unique among the cluster
// 2. init etcd client which is used to communicate with etcd server
// 3. create a ConfigInformer which is used to query cluster level config
// 4. create a session associated with current instance to keepalive with etcd server
// 5. register instance entity to etcd, so this instance can be discovered by other instances
// 6. register Destroy() to gpss shutdown hook, so we can destroy instance immediately when gpss is shutdown gracefully
func NewInstance(config *common.Config, customHandlers ...SessionHandler) (instance *Instance, err error) {
	if log == nil {
		log = gpss.Glogger
	}
	var (
		id            = generateInstanceId()
		clusterConfig = config.Cluster
	)
	instance = &Instance{
		Id:        id,
		ClusterId: clusterConfig.Id,
		Path:      Path{ClusterId: clusterConfig.Id},
	}
	// init etcd client
	log.Infof("init instance, instance id:%s, cluster id:%s", id, instance.ClusterId)
	if instance.Etcd, err = initEtcdClient(clusterConfig.Etcd); err != nil {
		log.Errorf("error init etcd client, config:%v, err:%v", config, err)
		return nil, err
	}

	// init cluster config informer
	log.Infof("[cluster event] instance joins, instance id:%s, cluster:%s", id, instance.ClusterId)
	if instance.ConfigInformer, err = NewConfigInformer(instance.Etcd, instance.Path); err != nil {
		return nil, err
	}

	// init grpc client proxy
	instance.ClientProxy = NewClientProxy(instance.Etcd, instance.Path)

	var (
		host                 string
		instanceAutoRegistry *InstanceAutoRegistry
		coordinator          *Coordinator
		sessionTimeout       int
		sessionHandlers      []SessionHandler
		session              *AutoReconnectSession
	)

	if host, err = instanceHost(clusterConfig); err != nil {
		log.Errorf("error get cluster instance host and port, err:%v", err)
		return nil, err
	}

	// init session handlers
	instanceAutoRegistry = NewInstanceAutoRegistry(id, instance.Path, host,
		config.ListenAddress.Port, config.Gpfdist.Port, clusterConfig.GetPort(), config.GetDebugPort())
	coordinator = NewCoordinator(id, instance.Path, instance.ConfigInformer, instance.Etcd, instance.ClientProxy)
	sessionHandlers = append(sessionHandlers, instanceAutoRegistry, coordinator)
	sessionHandlers = append(sessionHandlers, customHandlers...)

	// init session
	sessionTimeout = instance.ConfigInformer.GetIntConfig(ConfigSessionTimeout)
	log.Infof("create session with timeout: %ds", sessionTimeout)
	session = NewAutoReconnectSession(instance.Etcd, sessionTimeout, sessionHandlers...)

	instance.Session = session
	instance.Coordinator = coordinator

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

func instanceHost(config *common.ClusterConfig) (host string, err error) {
	if InsideKubernetesCluster() {
		// if instance is running inside a k8s cluster, then we should use pod ip directly,
		// in this scenario, [Client.Host] in config file is meaningless actually,
		// because pod is ephemeral and created dynamically
		host = GetPodIP()
		if config.Host != "" {
			log.Warn("config [Cluster.Host] is ignored, will use pod ip instead")
		}
	} else {
		host = config.Host
	}
	// we still can't get a valid host, so try to guess one
	if host == "" {
		host, err = guessHost()
		if err == nil {
			log.Warnf("[Cluster.Host] is unspecified, use host: %s, please specify it manually in config file if it's unexpected", host)
		}
	}
	return
}

// guessHost guesses a possible ip if host is not specified
// inspired by https://stackoverflow.com/questions/23558425/how-do-i-get-the-local-ip-address-in-go
func guessHost() (string, error) {
	const (
		protocol = "udp"
		endpoint = "8.8.8.8:80"
	)
	var (
		conn net.Conn
		err  error
	)
	// actually it does not establish any connection and the destination does not need to be reached at all
	if conn, err = net.Dial(protocol, endpoint); err != nil {
		return "", err
	}
	defer conn.Close()
	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP.String(), nil
}

// InstanceAutoRegistry is a session handler which will put instance to etcd when session is connected
type InstanceAutoRegistry struct {
	instanceId  string
	path        Path
	host        string
	port        int32
	gpfdistPort int32
	clusterPort int32
	debugPort   int32
}

func NewInstanceAutoRegistry(id string, path Path, host string,
	port, gpfdistPort, clusterPort, debugPort int32) *InstanceAutoRegistry {
	return &InstanceAutoRegistry{
		instanceId:  id,
		path:        path,
		host:        host,
		port:        port,
		gpfdistPort: gpfdistPort,
		clusterPort: clusterPort,
		debugPort:   debugPort,
	}
}

func (r *InstanceAutoRegistry) Connected(session *concurrency.Session) (err error) {
	var (
		entity = InstanceEntity{
			Id:          r.instanceId,
			Host:        r.host,
			Port:        r.port,
			GpfdistPort: r.gpfdistPort,
			ClusterPort: r.clusterPort,
			DebugPort:   r.debugPort,
			CreateTime:  time.Now().UnixMilli(),
		}
		bytes []byte
		etcd  = session.Client()
	)
	if bytes, err = json.Marshal(entity); err != nil {
		log.Errorf("error serialize instance entity to json, err:%v", err)
		return
	}
	// put instance with session's lease
	log.Infof("put instance, instance:%s, lease: %v", &entity, session.Lease())
	if _, err = etcd.Put(etcd.Ctx(), r.path.Instance(r.instanceId), string(bytes),
		v3.WithLease(session.Lease()),
	); err != nil {
		log.Errorf("error put instance, err:%v", err)
		return
	}
	return
}

func (r *InstanceAutoRegistry) Disconnected(_ *concurrency.Session) error {
	// nothing to do
	return nil
}
