package common

import (
	"context"
	"fmt"
	"os"
	"time"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/config"
)

func BuildK8sClient() (k8sClient client.Client, err error) {
	cfg, err := config.GetConfig()
	if err != nil {
		return nil, err
	}
	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	if err != nil {
		return nil, err
	}
	return k8sClient, nil
}

func GetServicesByName(cli client.Client, namespace string, name string) (service *v1.Service, err error) {
	service = &v1.Service{}
	err = cli.Get(context.Background(), client.ObjectKey{Name: name, Namespace: namespace}, service)
	if err != nil {
		return nil, err
	}
	return
}

func GetPodsTag(cli client.Client, namespace string, name string) (string, error) {
	pod := &v1.Pod{}
	err := cli.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, pod)
	if err != nil {
		return "", err
	}

	if val, ok := pod.Labels["app.kubernetes.io/app"]; ok {
		return val, nil
	}
	return "", nil
}

func GetPodRunningNode(cli client.Client, namespace string, name string) (string, error) {
	pod := &v1.Pod{}
	err := cli.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, pod)
	if err != nil {
		return "", err
	}
	return pod.Spec.NodeName, err
}

func getPodInfo() (string, string) {
	podName, _ := os.LookupEnv("HOSTNAME")
	namespace, _ := os.LookupEnv("NAMESPACE")
	return podName, namespace
}

// For GPSS running on k8s, the instance need to know external IP exposed for
// gpdb segments to access. This function is to get the GPFDIST service IP for
// creation external table url.
func GetExternalEndpoint(cli client.Client, wSeconds int) (externalIP string, externalPort int32, err error) {
	var (
		tag     string
		service *v1.Service
	)
	for i := 0; i < wSeconds; i++ {
		// waiting for tagged pod and service creation.
		time.Sleep(1 * time.Second)

		name, namespace := getPodInfo()
		tag, err = GetPodsTag(cli, namespace, name)
		if err != nil {
			return
		}
		if tag == "" {
			continue
		}

		service, err = GetServicesByName(cli, namespace, tag)
		if err != nil {
			if errors.IsNotFound(err) {
				continue
			}
			return
		}

		if service != nil {
			switch service.Spec.Type {
			case v1.ServiceTypeLoadBalancer:
				{
					if len(service.Status.LoadBalancer.Ingress) > 0 {
						externalIP = service.Status.LoadBalancer.Ingress[0].IP
						externalPort = service.Spec.Ports[0].Port
					}
				}
			case v1.ServiceTypeClusterIP:
				{
					externalIP = service.Spec.ClusterIP
					externalPort = service.Spec.Ports[0].Port
				}
			case v1.ServiceTypeNodePort:
				{
					if externalIP, err = GetPodRunningNode(cli, namespace, name); err != nil {
						return
					}
					externalPort = service.Spec.Ports[0].NodePort
				}
			}
			if externalIP != "" && externalPort != 0 {
				break
			}
		}
	}

	if externalIP == "" {
		err = fmt.Errorf("after waiting for %v seconds, service IP is still not available", wSeconds)
		return
	}
	return
}
