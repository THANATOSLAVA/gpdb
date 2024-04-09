package cluster

import (
	"context"
	"os"
	"os/exec"
	"path"
	"testing"

	v3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/services"
)

var T *testing.T

func TestCluster(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Cluster Suite")
}

var _ = BeforeSuite(func() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameClusterTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
	log = gpss.Glogger
	if isEtcdInstalled() {
		startEtcd()
	}
})

var _ = AfterSuite(func() {
	if isEtcdInstalled() {
		stopEtcd()
	}
})

var etcd *v3.Client
var etcdCtx context.Context
var etcdCtxCancel func()
var etcdCmd *exec.Cmd

func isEtcdInstalled() bool {
	p, err := exec.LookPath("etcd")
	return err == nil && p != ""
}

func startEtcd() {
	gpss.Glogger.Infof("start etcd...")
	etcdCtx, etcdCtxCancel = context.WithCancel(context.Background())
	etcdCmd = exec.CommandContext(etcdCtx, "etcd")

	err := etcdCmd.Start()
	if err != nil {
		T.Error(err)
	}

	etcd, err = v3.New(v3.Config{Endpoints: []string{"localhost:2379"},
		DialOptions: []grpc.DialOption{grpc.WithBlock()}})
	if err != nil {
		T.Error(err)
	}
}

func stopEtcd() {
	gpss.Glogger.Infof("stop etcd...")
	if etcd != nil {
		etcd.Close()
	}
	if etcdCtxCancel != nil {
		etcdCtxCancel()
	}
	if etcdCmd != nil {
		_ = etcdCmd.Wait()
	}
}

// clearKeys delete all keys under /gpss
func clearKeys() {
	gpss.Glogger.Infof("start to clear all keys")
	response, err := etcd.Delete(etcd.Ctx(), "/gpss", v3.WithPrefix())
	if err != nil {
		T.Errorf("error clear keys, err:%v", err)
	}
	gpss.Glogger.Infof("clear all keys finished, %d keys deleted", response.Deleted)
}

func getTestDataPath(filename string) string {
	src, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		T.Error("GPSS_SRC_PATH environment variable not set")
	}
	return path.Join(src, "cluster/testdata", filename)
}
