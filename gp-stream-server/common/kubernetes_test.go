package common

import (
	"context"
	"fmt"
	"net/http"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	mock "github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pivotal/gp-stream-server/utils/util"
	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("test get external IP", func() {
	var (
		cli      *mock.MockClient
		mockCtrl *gomock.Controller
		ctx      context.Context
	)

	BeforeEach(func() {
		ctx = context.Background()
		mockCtrl = gomock.NewController(T)
		cli = mock.NewMockClient(mockCtrl)
	})

	CreateNotFoundError := func() *errors.StatusError {
		return &errors.StatusError{
			ErrStatus: metav1.Status{
				Status:  metav1.StatusFailure,
				Code:    http.StatusNotFound,
				Reason:  metav1.StatusReasonNotFound,
				Details: &metav1.StatusDetails{},
			},
		}
	}

	It("test BuildK8sClient", func() {
		cli, err := BuildK8sClient()
		Expect(err).NotTo(BeNil())
		Expect(cli).To(BeNil())
	})

	It("test GetServicesByName", func() {
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "ready"
				return nil
			}).Times(1)
		svc, err := GetServicesByName(cli, "", "")
		Expect(err).To(BeNil())
		Expect(svc.Name).To(Equal("ready"))
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).Return(fmt.Errorf("not found")).Times(1)
		svc, err = GetServicesByName(cli, "", "")
		Expect(err).NotTo(BeNil())
		Expect(svc).To(BeNil())
		Expect(err.Error()).To(ContainSubstring("not found"))
	})

	It("test GetPodsTag", func() {
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		tag, err := GetPodsTag(cli, "", "")
		Expect(err).To(BeNil())
		Expect(tag).To(Equal("ready"))
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).Return(fmt.Errorf("not found")).Times(1)
		tag, err = GetPodsTag(cli, "", "")
		Expect(err).NotTo(BeNil())
		Expect(tag).To(Equal(""))
		Expect(err.Error()).To(ContainSubstring("not found"))

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{}
				return nil
			}).Times(1)
		tag, err = GetPodsTag(cli, "", "")
		Expect(err).To(BeNil())
		Expect(tag).To(Equal(""))
	})

	It("test GetPodRunningNode", func() {
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				pod.Spec.NodeName = "localhost"
				return nil
			}).Times(1)
		host, err := GetPodRunningNode(cli, "", "")
		Expect(err).To(BeNil())
		Expect(host).To(Equal("localhost"))
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).Return(fmt.Errorf("not found")).Times(1)
		host, err = GetPodRunningNode(cli, "", "")
		Expect(err).NotTo(BeNil())
		Expect(host).To(Equal(""))
		Expect(err.Error()).To(ContainSubstring("not found"))

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Spec.NodeName = ""
				return nil
			}).Times(1)
		host, err = GetPodRunningNode(cli, "", "")
		Expect(err).To(BeNil())
		Expect(host).To(Equal(""))
	})

	It("test getPodInfo", func() {
		_, namespace := getPodInfo()
		Expect(namespace).To(Equal(""))
	})

	It("test InsideKubernetesCluster", func() {
		inside := util.InsideKubernetesCluster()
		Expect(inside).To(Equal(false))
	})

	It("test GetPodIP", func() {
		ip := util.GetPodIP()
		Expect(ip).To(Equal(""))
	})

	It("test GetExternalEndpoint", func() {
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "ready"
				svc.Spec.Type = v1.ServiceTypeLoadBalancer
				svc.Spec.Ports = []v1.ServicePort{{Port: 8090}}
				svc.Status.LoadBalancer.Ingress = []v1.LoadBalancerIngress{{IP: "127.0.0.1"}}
				return nil
			}).Times(1)
		ip, port, err := GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal("127.0.0.1"))
		Expect(port).To(Equal(int32(8090)))
		Expect(err).To(BeNil())

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "ready"
				svc.Spec.Type = v1.ServiceTypeClusterIP
				svc.Spec.Ports = []v1.ServicePort{{Port: 8090}}
				svc.Spec.ClusterIP = "127.0.0.1"
				return nil
			}).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal("127.0.0.1"))
		Expect(port).To(Equal(int32(8090)))
		Expect(err).To(BeNil())

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "ready"
				svc.Spec.Type = v1.ServiceTypeNodePort
				svc.Spec.Ports = []v1.ServicePort{{Port: 8090, NodePort: 32000}}
				svc.Spec.ClusterIP = "127.0.0.1"
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				pod.Spec.NodeName = "localhost"
				return nil
			}).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal("localhost"))
		Expect(port).To(Equal(int32(32000)))
		Expect(err).To(BeNil())

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "ready"
				svc.Spec.Type = v1.ServiceTypeNodePort
				svc.Spec.Ports = []v1.ServicePort{{Port: 8090, NodePort: 32000}}
				svc.Spec.ClusterIP = "127.0.0.1"
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).Return(fmt.Errorf("connection failed")).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal(""))
		Expect(port).To(Equal(int32(0)))
		Expect(err).NotTo(BeNil())

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				svc, ok := obj.(*v1.Service)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", svc)
				}
				svc.Name = "not-ready"
				svc.Status.LoadBalancer.Ingress = []v1.LoadBalancerIngress{{IP: ""}}
				return fmt.Errorf("service is not ready")
			}).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal(""))
		Expect(port).To(Equal(int32(0)))
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("service is not ready"))

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{"app.kubernetes.io/app": "ready"}
				return nil
			}).Times(1)
		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).Return(CreateNotFoundError()).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal(""))
		Expect(port).To(Equal(int32(0)))
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("service IP is still not available"))

		cli.EXPECT().Get(ctx, gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
			func(_ context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				pod, ok := obj.(*v1.Pod)
				if !ok {
					return fmt.Errorf("unexpected object type: %T", pod)
				}
				pod.Labels = map[string]string{}
				return nil
			}).Times(1)
		ip, port, err = GetExternalEndpoint(cli, 1)
		Expect(ip).To(Equal(""))
		Expect(port).To(Equal(int32(0)))
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring("service IP is still not available"))
	})
})
