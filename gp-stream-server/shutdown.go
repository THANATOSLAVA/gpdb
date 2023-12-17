package gpss

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
)

var (
	RootContext, cancelRootContext       = context.WithCancel(context.Background())
	isShuttingDown                 int32 = 0
	shutdownHooksMutex             sync.Mutex
	shutdownHooks                  []func()
	Shutdown                       = make(chan struct{})
)

func IsShuttingDown() bool {
	return atomic.LoadInt32(&isShuttingDown) != 0
}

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
		defer close(Shutdown)
		s := <-ch
		Glogger.Infof("received signal:%v", s)
		cancelRootContext()
		atomic.CompareAndSwapInt32(&isShuttingDown, 0, 1)
		shutdownHooksMutex.Lock()
		defer shutdownHooksMutex.Unlock()
		// invoke shutdown hook in reverse order
		for i := len(shutdownHooks) - 1; i >= 0; i-- {
			shutdownHooks[i]()
		}
		Glogger.Infof("all shutdown hook finished...")
	}()
}
