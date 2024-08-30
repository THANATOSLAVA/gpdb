package cluster

import (
	"context"
	"sync"
	"time"

	v3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

// SessionHandler is a handler to handle session connect/disconnect events
type SessionHandler interface {
	//Connected is invoked when session is connected
	Connected(session *concurrency.Session) error

	// Disconnected is invoked when session is disconnected
	Disconnected(session *concurrency.Session) error
}

// AutoReconnectSession wraps concurrency.Session and add auto-reconnect feature
type AutoReconnectSession struct {
	mu             sync.Mutex
	etcd           *v3.Client
	session        *concurrency.Session
	sessionTimeout int
	closed         bool
	ctx            context.Context
	ctxCancel      context.CancelFunc
	handlers       []SessionHandler
}

func NewAutoReconnectSession(etcd *v3.Client, sessionTimeout int, handlers ...SessionHandler) *AutoReconnectSession {
	ctx, cancel := context.WithCancel(context.Background())
	s := &AutoReconnectSession{
		etcd:           etcd,
		sessionTimeout: sessionTimeout,
		closed:         false,
		ctx:            ctx,
		ctxCancel:      cancel,
		handlers:       handlers,
	}
	go s.reconnect()
	return s
}

func (s *AutoReconnectSession) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	log.Infof("close auto reconnect session")
	s.closed = true
	s.ctxCancel()
}

func (s *AutoReconnectSession) IsClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *AutoReconnectSession) reconnect() {
	// session is read/written only by this goroutine, so there's no lock to guard it
	for !s.IsClosed() {
		// session is not connected, try to connect
		if s.session == nil {
			// use s.ctx as session's parent context, so if s.ctx is canceled, session will be closed
			session, err := concurrency.NewSession(s.etcd, concurrency.WithTTL(s.sessionTimeout),
				concurrency.WithContext(s.ctx))
			if err != nil {
				// maybe network is unstable now, sleep 1s and retry
				log.Errorf("error create session,err:%v", err)
				time.Sleep(time.Second)
				continue
			}
			log.Infof("session connected, lease:%d", session.Lease())
			for _, handler := range s.handlers {
				if err = handler.Connected(session); err != nil {
					log.Errorf("error execute session connect handler, err:%v", err)
					break
				}
			}
			// there's some error when execute session connect handler
			// we consider this situation as session is not connected successfully and should retry later
			if err != nil {
				if err = session.Close(); err != nil {
					log.Errorf("error close session, err:%v", err)
				}
				time.Sleep(time.Second)
				continue
			}
			s.session = session
		} else {
			// Worker will block here, if session is connected.
			// session is already connected, wait session expired, there may be two reasons:
			// 1.network is broken, can't send keepalive requests to etcd
			// 2.AutoReconnectSession is closed(because instance is going to shut down), ctx is canceled
			<-s.session.Done()
			session := s.session
			s.session = nil
			log.Warnf("session disconnected, lease:%d", session.Lease())
			for _, handler := range s.handlers {
				if err := handler.Disconnected(session); err != nil {
					log.Errorf("error execute session disconnect handler, err:%v", err)
					break
				}
			}
		}
	}
}

type waitingChannelCloseCtx struct {
	context.Context
	done <-chan struct{}
}

func (c waitingChannelCloseCtx) Done() <-chan struct{} {
	return c.done
}

func (c waitingChannelCloseCtx) Err() error {
	select {
	case <-c.done:
		return context.Canceled
	default:
		return nil
	}
}

func sessionContext(session *concurrency.Session) waitingChannelCloseCtx {
	return waitingChannelCloseCtx{Context: context.Background(), done: session.Done()}
}
