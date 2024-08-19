package gpfdist

import (
	"crypto/tls"
	"fmt"
	"net"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/valyala/fasthttp"
)

var _ Server = (*ServerImpl)(nil)

// Server is a http server which supports gpfdist protocol and mainly communicates with gpdb segments
// via readable/writable external table.
type Server interface {
	Start(tlsConfig *tls.Config) error
	Stop() error
	SessionAttach(session Session)
	SessionDetach(key string)
	SessionAlreadyAttached(key string) (Session, bool)
}

type ServerImpl struct {
	mu             sync.RWMutex
	ListenAddress  string
	fastHttpServer *fasthttp.Server
	sessions       map[string]Session
	protocol0      *Protocol0
	protocol1      *Protocol1
}

func (server *ServerImpl) Start(tlsConfig *tls.Config) (err error) {
	var listener net.Listener
	if tlsConfig == nil {
		listener, err = net.Listen("tcp", server.ListenAddress)
	} else {
		listener, err = tls.Listen("tcp", server.ListenAddress, tlsConfig)
	}
	if err != nil {
		err = util.ErrWrap(err, "listen fail")
		return
	}
	gpss.Glogger.Infof("gpfdist listening on %s", server.ListenAddress)
	go func() {
		err := server.fastHttpServer.Serve(listener)
		// The error could be caused by the Shutdown call.
		gpss.Glogger.Debugf("gpfdist http serve fails with error: %v+", err)
	}()
	return
}

func (server *ServerImpl) Stop() error {
	gpss.Glogger.Infof("stop gpfdist server...")
	server.mu.RLock()
	defer server.mu.RUnlock()
	if len(server.sessions) != 0 {
		gpss.Glogger.Warnf("gpfdist server session size:%v, maybe there's a session leak", len(server.sessions))
	}
	return server.fastHttpServer.Shutdown()
}

func (server *ServerImpl) SessionAttach(session Session) {
	log := gpss.Glogger
	if l, ok := session.(gpss.Logger); ok {
		log = l
	}

	server.mu.Lock()
	defer server.mu.Unlock()
	key := session.Key()
	if _, ok := server.sessions[key]; ok {
		log.Warnf("session already attached, key:%v", key)
	}
	log.Infof("session attached, key:%v", key)
	server.sessions[key] = session
}

func (server *ServerImpl) SessionDetach(key string) {
	server.mu.Lock()
	defer server.mu.Unlock()
	if session, ok := server.sessions[key]; ok {
		delete(server.sessions, key)

		log := gpss.Glogger
		if l, ok := session.(gpss.Logger); ok {
			log = l
		}
		log.Infof("session detached, key:%v", key)
	}
}

func (server *ServerImpl) SessionAlreadyAttached(key string) (Session, bool) {
	server.mu.RLock()
	defer server.mu.RUnlock()
	session, ok := server.sessions[key]
	return session, ok
}

func (server *ServerImpl) getSession(key string) Session {
	server.mu.RLock()
	defer server.mu.RUnlock()
	return server.sessions[key]
}

func (server *ServerImpl) RequestHandler(ctx *fasthttp.RequestCtx) {
	session := server.getSession(string(ctx.Path()))
	if session == nil {
		ctx.NotFound()
		return
	}

	switch version := string(ctx.Request.Header.Peek(HeaderProtocol)); version {
	case ProtocolV0:
		server.protocol0.handle(session.(*WriteSession), ctx)
	case ProtocolV1:
		server.protocol1.handle(session.(*ReadSession), ctx)
	default:
		// maybe it's a s3 config server request
		if s3 := ctx.Request.Header.Peek(S3_Req_Header); s3 != nil {
			server.protocol1.handle(session.(*ReadSession), ctx)
			return
		}
		ctx.Error(fmt.Sprintf("header %s value is illegal", HeaderProtocol), fasthttp.StatusBadRequest)
	}
}

func NewServer(ListenAddress string) Server {
	server := &ServerImpl{
		ListenAddress: ListenAddress,
		sessions:      make(map[string]Session),
		protocol0:     &Protocol0{},
		protocol1:     &Protocol1{},
	}
	server.fastHttpServer = &fasthttp.Server{
		Handler: server.RequestHandler,
	}
	return server
}
