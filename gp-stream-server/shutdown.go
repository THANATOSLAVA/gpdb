package gpss

import (
	"context"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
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
	exe, _ := os.Executable()
	if filepath.Base(exe) == "gpsscli" {
		return
	}
	// ignore sigpipe signal to avoid crashing when write to closed pipe
	signal.Ignore(syscall.SIGPIPE)
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	go func() {
		defer close(Shutdown)
		for s := range ch {
			Glogger.Infof("received signal:%v", s)
			switch s {
			case syscall.SIGQUIT:
				// dump goroutines
				buf := make([]byte, 1<<20 /*1mb*/)
				runtime.Stack(buf, true)
				Glogger.Infof("goroutine dump:\n%s", string(buf))
			case syscall.SIGTERM, syscall.SIGINT:
				// graceful shutdown
				cancelRootContext()
				atomic.CompareAndSwapInt32(&isShuttingDown, 0, 1)
				shutdownHooksMutex.Lock()
				// invoke shutdown hook in reverse order
				for i := len(shutdownHooks) - 1; i >= 0; i-- {
					shutdownHooks[i]()
				}
				shutdownHooksMutex.Unlock()
				Glogger.Infof("all shutdown hook finished...")
				return
			}
		}
	}()
}
