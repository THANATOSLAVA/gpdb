package cluster

import (
	"context"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	v3 "go.etcd.io/etcd/client/v3"
	"google.golang.org/grpc"
	"time"
)

var _ = Describe("ClusterConfigTest", func() {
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
	It("config informer test", func() {
		path := Path{ClusterId: "dev"}
		client, err := v3.New(v3.Config{Endpoints: []string{"localhost:2379"},
			DialOptions: []grpc.DialOption{grpc.WithBlock()}})
		Expect(err).NotTo(HaveOccurred())
		defer client.Close()

		configInformer, err := NewConfigInformer(client, path)
		Expect(err).NotTo(HaveOccurred())

		configs := []Config{ConfigSessionTimeout, ConfigSchedulerGlobalReschedulingThreshold, ConfigSchedulerInspectionInterval}
		// we don't set config now, all configs should have default values
		for _, config := range configs {
			value := configInformer.GetStringConfig(config)
			Expect(value).To(Equal(config.DefaultValue()))
		}

		// set all configs with new value via etcd client
		values := []string{"100", "77", "21"}
		intValues := []int{100, 77, 21}
		for i, config := range configs {
			_, err = etcd.Put(ctx, path.Config(config.String()), values[i])
			Expect(err).NotTo(HaveOccurred())
		}

		time.Sleep(100 * time.Millisecond)

		// we should get all new config values via configInformer!
		for i, config := range configs {
			stringValue := configInformer.GetStringConfig(config)
			intValue, err := configInformer.GetIntConfig(config)
			Expect(err).NotTo(HaveOccurred())
			Expect(stringValue).To(Equal(values[i]))
			Expect(intValue).To(Equal(intValues[i]))
		}

		_, err = etcd.Delete(ctx, path.Configs(), v3.WithPrefix())
		Expect(err).NotTo(HaveOccurred())

		time.Sleep(100 * time.Millisecond)

		// configs are deleted, all configs should have default values
		for _, config := range configs {
			value := configInformer.GetStringConfig(config)
			Expect(value).To(Equal(config.DefaultValue()))
		}
	})
})
