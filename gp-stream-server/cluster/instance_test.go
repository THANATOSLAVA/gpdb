package cluster

import (
	"context"
	"encoding/json"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
	"google.golang.org/grpc"
)

var _ = Describe("ClusterInstanceTest", func() {
	var (
		ctx        context.Context
		cancelFunc context.CancelFunc
	)
	BeforeEach(func() {
		if !isEtcdInstalled() {
			Skip("etcd is unavailable, skip tests")
			return
		}
		clearKeys()
		ctx, cancelFunc = context.WithCancel(context.Background())
	})
	AfterEach(func() {
		cancelFunc()
	})
	It("cluster instance test", func() {
		path := Path{ClusterId: "dev"}
		client, err := v3.New(v3.Config{Endpoints: []string{"localhost:2379"},
			DialOptions: []grpc.DialOption{grpc.WithBlock()}})
		Expect(err).NotTo(HaveOccurred())
		defer client.Close()

		connected := make(chan struct{})

		_, _ = client.Put(ctx, path.Config(ConfigSessionTimeout.String()), "1")
		config := &common.Config{Cluster: &common.ClusterConfig{Id: "dev"}}
		instance, err := NewInstance(config, &sessionStatusWatcher{connected: connected})
		Expect(err).NotTo(HaveOccurred())

		// wait instance register
		<-connected
		response, err := client.Get(ctx, path.Instance(instance.Id))
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Count).To(Equal(int64(1)))

		var jobEntity JobEntity
		err = json.Unmarshal(response.Kvs[0].Value, &jobEntity)
		Expect(err).NotTo(HaveOccurred())
		Expect(jobEntity.Id).To(Equal(instance.Id))

		ch := client.Watch(ctx, path.Instance(instance.Id))
		instance.Destroy()

		// instance should be deleted automatically, we should wait for a while
		waitDeleted(ch, 5*time.Second)

		response, err = client.Get(ctx, path.Instance(instance.Id))
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Count).To(Equal(int64(0)))
	})

	It("cluster coordinator election test", func() {
		path := Path{ClusterId: "dev"}
		client, err := v3.New(v3.Config{Endpoints: []string{"localhost:2379"},
			DialOptions: []grpc.DialOption{grpc.WithBlock()}})
		Expect(err).NotTo(HaveOccurred())
		defer client.Close()
		_, _ = client.Put(ctx, path.Config(ConfigSessionTimeout.String()), "1")

		// start instance1
		config := &common.Config{Cluster: &common.ClusterConfig{Id: "dev"}}
		instance1, err := NewInstance(config)
		Expect(err).NotTo(HaveOccurred())

		time.Sleep(200 * time.Millisecond)

		response, err := client.Get(ctx, path.Coordinator(), v3.WithFirstCreate()...)
		Expect(err).NotTo(HaveOccurred())
		coordinator := string(response.Kvs[0].Value)
		// coordinator should be instance1
		Expect(coordinator).To(Equal(instance1.Id))

		// start instance2
		config = &common.Config{Cluster: &common.ClusterConfig{Id: "dev"}}
		instance2, err := NewInstance(config)

		time.Sleep(200 * time.Millisecond)

		response, err = client.Get(ctx, path.Coordinator(), v3.WithFirstCreate()...)
		Expect(err).NotTo(HaveOccurred())
		coordinator = string(response.Kvs[0].Value)
		// coordinator should still be instance1
		Expect(coordinator).To(Equal(instance1.Id))

		// destroy instance1
		ch := client.Watch(ctx, path.Instance(instance1.Id))
		instance1.Destroy()
		waitDeleted(ch, 5*time.Second)

		response, err = client.Get(ctx, path.Coordinator(), v3.WithFirstCreate()...)
		Expect(err).NotTo(HaveOccurred())
		coordinator = string(response.Kvs[0].Value)
		// coordinator should be instance2 now
		Expect(coordinator).To(Equal(instance2.Id))
	})
})

func waitDeleted(watchChan v3.WatchChan, timeout time.Duration) {
	tc := time.After(timeout)
	for {
		select {
		case <-tc:
			return
		case wr := <-watchChan:
			Expect(wr.Err()).NotTo(HaveOccurred())
			for _, event := range wr.Events {
				if event.Type == v3.EventTypeDelete {
					return
				}
			}
		}
	}
}

type sessionStatusWatcher struct {
	connected    chan struct{}
	disconnected chan struct{}
}

func (w *sessionStatusWatcher) Connected(_ *concurrency.Session) error {
	if w.connected != nil {
		close(w.connected)
	}
	return nil
}

func (w *sessionStatusWatcher) Disconnected(_ *concurrency.Session) error {
	if w.disconnected != nil {
		close(w.disconnected)
	}
	return nil
}
