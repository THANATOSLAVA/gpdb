package gpfdist

import "sync"

var mu sync.Mutex
var instance Server

func Instance() Server {
	mu.Lock()
	defer mu.Unlock()
	return instance
}

func SetInstance(server Server) {
	mu.Lock()
	defer mu.Unlock()
	instance = server
}
