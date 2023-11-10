package cluster

import "os"

// InsideKubernetesCluster detects if current gpss is running inside a kubernetes cluster
// @see https://stackoverflow.com/questions/36639062/how-do-i-tell-if-my-container-is-running-inside-a-kubernetes-cluster
func InsideKubernetesCluster() bool {
	host := os.Getenv("KUBERNETES_SERVICE_HOST")
	port := os.Getenv("KUBERNETES_SERVICE_PORT")
	return len(host) != 0 && len(port) != 0
}

// GetPodIP returns the ip of current pod
func GetPodIP() string {
	return os.Getenv("POD_IP")
}
