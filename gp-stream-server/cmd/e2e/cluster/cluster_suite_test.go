package cluster_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/cluster"
	v3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	_instances                    []*ClusterInstance
	_testDB                       db.GPDBConnection
	_basePort                     = 5010
	_clusterId                    = "e2e"
	_path                         = cluster.Path{ClusterId: _clusterId}
	T                             *testing.T
)

func TestCluster(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Cluster Suite")
}

var _ = BeforeSuite(func() {
	_testDB = testutil.OpenTestDbConnection()
	if isEtcdInstalled() {
		startEtcd()
	}
	testutil.CreateTopic(_topic, 1, _brokers)
})

var _ = AfterSuite(func() {
	_testDB.Close()
	suiteCancelFunc()
	if isEtcdInstalled() {
		stopEtcd()
	}
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
	if !isEtcdInstalled() {
		Skip("etcd is unavailable, skip tests")
		return
	}
	clearEtcdKeys()
	err := StartCluster(3)
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
	err := StopCluster()
	Expect(err).NotTo(HaveOccurred())
})

type ClusterInstance struct {
	mu      sync.Mutex
	running bool
	// an index to identify different instances, if starting a cluster with 3 instances, their ids are 0,1,2
	id int
	// the port to accept gpsscli grpc requests
	port int
	// the port to accept gpfdist protocol requests
	gpfdistPort int
	// the port to accept internal grpc requests between instances in a cluster
	clusterPort int
	configFile  string
	cmd         *exec.Cmd
}

func NewClusterInstance(id int) *ClusterInstance {
	var (
		port        = _basePort + id*10
		gpfdistPort = port + 1
		clusterPort = port + 2
	)
	return &ClusterInstance{
		id:          id,
		port:        port,
		gpfdistPort: gpfdistPort,
		clusterPort: clusterPort,
	}
}

func (instance *ClusterInstance) Start() (err error) {
	instance.mu.Lock()
	defer instance.mu.Unlock()
	log.Printf("try to start cluster instance %s ", instance)
	defer func() {
		if err == nil {
			log.Print("start cluster instance success")
		} else {
			log.Printf("error start cluster instance, err:%v", err)
		}
	}()
	if instance.running {
		log.Print("cluster instance is running now, ignore it")
		return nil
	}
	if err = instance.generateConfigFile(); err != nil {
		return err
	}
	var (
		cmd    *exec.Cmd
		output <-chan string
		ops    testutil.Flager
	)
	ops = testutil.WithGpssArgsPrefix(testutil.WithArgument(testutil.EmptyFlag(), instance.configFile))
	// start process
	if cmd, output, err = testutil.StartGpssServerWithPath(
		suiteContext, testutil.GpssProgramForTest,
		ops, false); err != nil {
		return err
	}
	go func() {
		for o := range output {
			log.Printf("[instance-%d] %s", instance.id, o)
		}
	}()
	instance.cmd = cmd
	instance.running = true
	return nil
}

func (instance *ClusterInstance) Stop() (err error) {
	instance.mu.Lock()
	defer instance.mu.Unlock()
	log.Printf("try to stop cluster instance %s", instance)
	defer func() {
		if err == nil {
			log.Print("stop cluster instance success")
		}
	}()
	if !instance.running {
		log.Print("cluster instance is not running now, ignore it")
		return nil
	}
	// send a signal to stop process
	if cmd := instance.cmd; cmd != nil {
		if err = cmd.Process.Signal(syscall.SIGTERM); err != nil {
			return err
		}
		cmd.Process.Wait()
		instance.cmd = nil
	}
	instance.running = false
	// remove generated config file
	if err = os.Remove(instance.configFile); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return nil
}

func (instance *ClusterInstance) String() string {
	return fmt.Sprintf("[id:%d, port:%d, gpfdistPort:%d, clusterPort:%d, config file:%s]",
		instance.id, instance.port, instance.gpfdistPort, instance.clusterPort, instance.configFile)
}

func (instance *ClusterInstance) generateConfigFile() error {
	const (
		contentTemplate = `
		{
		  "Cluster": {
			"Id": "%s",
			"Port": %d
		  },
		  "ListenAddress": {
			"Port": %d
		  },
		  "Gpfdist": {
			"Port": %d
		  }
		}`
		fileNameTemplate = "/tmp/gpss-cluster-instance-%d.json"
	)
	var (
		content = fmt.Sprintf(contentTemplate, _clusterId, instance.clusterPort, instance.port, instance.gpfdistPort)
		file    = fmt.Sprintf(fileNameTemplate, instance.id)
		err     error
	)
	if err = os.WriteFile(file, []byte(content), 0666); err != nil {
		return err
	}
	instance.configFile = file
	return nil
}

// startCluster starts a gpss cluster with #instanceCount instances
func StartCluster(instanceCount int) (err error) {
	log.Printf("start cluster with %d instances", instanceCount)
	_instances = make([]*ClusterInstance, instanceCount, instanceCount)
	for i := 0; i < instanceCount; i++ {
		_instances[i] = NewClusterInstance(i)
		if err = _instances[i].Start(); err != nil {
			return err
		}
	}
	log.Print("start cluster success")
	return nil
}

// StopCluster stops the gpss cluster
func StopCluster() (err error) {
	log.Printf("stop cluster with %d instances", len(_instances))
	for _, instance := range _instances {
		if instance == nil {
			continue
		}
		if err = instance.Stop(); err != nil {
			return err
		}
	}
	log.Print("stop cluster success")
	return nil
}

var etcd *v3.Client
var etcdCtx context.Context
var etcdCtxCancel func()
var etcdCmd *exec.Cmd

func isEtcdInstalled() bool {
	p, err := exec.LookPath("etcd")
	return err == nil && p != ""
}

func startEtcd() {
	log.Print("start etcd...")
	etcdCtx, etcdCtxCancel = context.WithCancel(context.Background())
	etcdCmd = exec.CommandContext(etcdCtx, "etcd")

	var err error
	if err = etcdCmd.Start(); err != nil {
		T.Error(err)
	}
	if etcd, err = v3.New(v3.Config{Endpoints: []string{"localhost:2379"},
		DialOptions: []grpc.DialOption{grpc.WithBlock()}}); err != nil {
		T.Error(err)
	}
}

func stopEtcd() {
	log.Print("stop etcd...")
	if etcd != nil {
		etcd.Close()
	}
	if etcdCtxCancel != nil {
		etcdCtxCancel()
	}
	if etcdCmd != nil {
		etcdCmd.Wait()
	}
}

// clearKeys delete all keys under /gpss
func clearEtcdKeys() {
	log.Printf("start to clear all keys")
	response, err := etcd.Delete(etcd.Ctx(), "/gpss", v3.WithPrefix())
	if err != nil {
		T.Errorf("error clear keys, err:%v", err)
	}
	log.Printf("clear all keys finished, %d keys deleted", response.Deleted)
}

func queryJobIdByJobName(ctx context.Context, jobName string) (string, error) {
	key := fmt.Sprintf("/gpss/%s/jobs/name/%s", _clusterId, jobName)
	res, err := etcd.Get(ctx, key)
	if err != nil {
		return "", err
	}
	if len(res.Kvs) == 0 {
		return "", errors.New("job not found")
	}
	return string(res.Kvs[0].Value), nil
}

func queryCurrentRunningInstance(ctx context.Context, jobName string) (*ClusterInstance, error) {
	jobId, err := queryJobIdByJobName(ctx, jobName)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("/gpss/%s/jobs/lease/%s", _clusterId, jobId)
	res, err := etcd.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	targetInstanceId := string(res.Kvs[0].Value)
	log.Printf("job %s is running on instance:%s", jobId, targetInstanceId)

	key = fmt.Sprintf("/gpss/%s/instances/%s", _clusterId, targetInstanceId)
	if res, err = etcd.Get(ctx, key); err != nil {
		return nil, err
	}
	if len(res.Kvs) == 0 {
		return nil, errors.New("instance not found")
	}

	var targetInstance struct {
		Id          string
		host        string
		ClusterPort int
	}
	if err = json.Unmarshal(res.Kvs[0].Value, &targetInstance); err != nil {
		return nil, err
	}
	for _, instance := range _instances {
		if instance.clusterPort == targetInstance.ClusterPort {
			return instance, nil
		}
	}
	return nil, errors.New("instance not found")
}

func waitFailOver(ctx context.Context, jobName string) (<-chan struct{}, error) {
	var (
		jobId string
		key   string
		err   error
		res   *v3.GetResponse
	)
	if jobId, err = queryJobIdByJobName(ctx, jobName); err != nil {
		return nil, err
	}
	key = fmt.Sprintf("/gpss/%s/jobs/lease/%s", _clusterId, jobId)
	for ctx.Err() == nil {
		if res, err = etcd.Get(ctx, key); err != nil {
			log.Printf("error get job lease:%v", err)
			return nil, err
		}
		// if we can't find any job lease now, maybe job is not scheduled yet, we just wait and retry
		if len(res.Kvs) == 0 {
			time.Sleep(time.Second)
			continue
		}
		break
	}

	finished := make(chan struct{})
	currentInstance := string(res.Kvs[0].Value)
	log.Printf("job %s is running on instance:%s", jobId, currentInstance)
	ctx, cancel := context.WithCancel(ctx)
	ch := etcd.Watch(ctx, key)
	go func() {
		defer cancel()
		for wr := range ch {
			if wr.Err() != nil {
				log.Printf("error watch job lease, err:%v", wr.Err())
				return
			}
			for _, event := range wr.Events {
				log.Printf("receive watch event:%v", event)
				if event.Type == v3.EventTypeDelete {
					continue
				}
				v := string(event.Kv.Value)
				log.Printf("job %s failover from instance %s to instance %s", jobId, currentInstance, v)
				close(finished)
				return
			}
		}
	}()
	return finished, nil
}
func queryCoordinatorId(ctx context.Context) (string, error) {
	gr, err := etcd.Get(suiteContext, _path.Coordinator(), v3.WithFirstCreate()...)
	if err != nil {
		return "", err
	}
	if len(gr.Kvs) != 1 {
		return "", errors.New("coordinator not found")
	}
	return string(gr.Kvs[0].Value), nil
}
