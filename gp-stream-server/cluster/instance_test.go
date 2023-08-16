package cluster

import (
	"context"
	"encoding/json"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	v3 "go.etcd.io/etcd/client/v3"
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

		instance, err := NewInstance(&common.ClusterConfig{Id: "dev"})
		Expect(err).NotTo(HaveOccurred())

		response, err := client.Get(ctx, path.Instance(instance.Id))
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Count).To(Equal(int64(1)))

		var jobEntity JobEntity
		err = json.Unmarshal(response.Kvs[0].Value, &jobEntity)
		Expect(err).NotTo(HaveOccurred())
		Expect(jobEntity.Id).To(Equal(instance.Id))
		Expect(response.Kvs[0].Lease).To(Equal(int64(instance.Session.Lease())))

		instance.Destroy()

		// instance should be deleted automatically
		response, err = client.Get(ctx, path.Instance(instance.Id))
		Expect(err).NotTo(HaveOccurred())
		Expect(response.Count).To(Equal(int64(0)))
	})
})
