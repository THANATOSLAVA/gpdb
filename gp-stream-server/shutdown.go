package gpss

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
)

var RootContext, cancelRootContext = context.WithCancel(context.Background())

var isShuttingDown int32 = 0

func IsShuttingDown() bool {
	return atomic.LoadInt32(&isShuttingDown) != 0
}

var shutdownHooks []func()
var shutdownHooksMutex sync.Mutex

func AddShutdownHook(hook func()) {
	shutdownHooksMutex.Lock()
	defer shutdownHooksMutex.Unlock()
	shutdownHooks = append(shutdownHooks, hook)
}

func init() {
	// ignore sigpipe signal to avoid crashing when write to closed pipe
	signal.Ignore(syscall.SIGPIPE)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		<-ch
		cancelRootContext()
		atomic.CompareAndSwapInt32(&isShuttingDown, 0, 1)
		shutdownHooksMutex.Lock()
		defer shutdownHooksMutex.Unlock()
		var wg sync.WaitGroup
		for _, hook := range shutdownHooks {
			wg.Add(1)
			go func(fn func()) {
				defer wg.Done()
				fn()
			}(hook)
		}
		wg.Wait()
		os.Exit(0)
	}()
}
