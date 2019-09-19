// +build !fasthttp

package gpfdist

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"net"
	"net/http"
	"sync"

	"github.com/pivotal/gp-stream-server/utils/flow"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type Server interface {
	AddFlow(prefix string, key string, flow flow.GetFlow)
	GetFlow(fullkey string) flow.GetFlow
	DeleteFlow(prefix string, key string)

	SetSSL(CertFile string, KeyFile string, CaFile string)
	Start()
	StartTLS()
	Stop() error
}

type ServerImpl struct {
	ListenAddress string
	CertFile      string
	KeyFile       string
	CaFile        string

	httpServer  http.Server
	listener    net.Listener
	flowManager map[string]flow.GetFlow
	flowLock    sync.Mutex
}

func NewServer(ListenAddress string) Server {
	return &ServerImpl{
		flowManager:   make(map[string]flow.GetFlow),
		ListenAddress: ListenAddress,
	}
}

func (server *ServerImpl) SetSSL(CertFile string, KeyFile string, CaFile string) {
	server.CertFile = CertFile
	server.KeyFile = KeyFile
	server.CaFile = CaFile
}

func (server *ServerImpl) AddFlow(prefix string, key string, flow flow.GetFlow) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	fullkey := fmt.Sprintf("/%s/%s", prefix, key)
	server.flowManager[fullkey] = flow
}

func (server *ServerImpl) GetFlow(fullkey string) flow.GetFlow {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	flow, ok := server.flowManager[fullkey]
	if !ok {
		return nil
	}
	return flow
}

func (server *ServerImpl) DeleteFlow(prefix string, key string) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	fullkey := fmt.Sprintf("/%s/%s", prefix, key)
	delete(server.flowManager, fullkey)
}

func (server *ServerImpl) Stop() error {
	if server.listener != nil {
		defer server.listener.Close()
	}
	return server.httpServer.Shutdown(context.Background())
}

func (server *ServerImpl) Start() {
	var err error
	server.listener, err = net.Listen("tcp", server.ListenAddress)
	if err != nil {
		gplog.Fatal(err, "Listen fail")
	} else {
		gplog.Info("gpfdist listening on %s", server.ListenAddress)
	}

	server.httpServer = http.Server{
		Handler: server,
	}

	go server.httpServer.Serve(server.listener)
}
func (server *ServerImpl) StartTLS() {
	var err error

	cert, err := tls.LoadX509KeyPair(server.CertFile, server.KeyFile)
	gplog.FatalOnError(err, "could not load TLS keys for gpfdist")
	certPool := x509.NewCertPool()
	ca, err := ioutil.ReadFile(server.CaFile)
	gplog.FatalOnError(err, "could not read ca file for gpfdist")

	if ok := certPool.AppendCertsFromPEM(ca); !ok {
		gplog.Fatal(fmt.Errorf("could not append ca for gpfdist"), "")
	}
	tlsConfig := &tls.Config{
		ClientAuth:   tls.NoClientCert,
		Certificates: []tls.Certificate{cert},
		ClientCAs:    certPool,
	}
	server.listener, err = tls.Listen("tcp", server.ListenAddress, tlsConfig)
	gplog.FatalOnError(err, "Listen fail")

	server.httpServer = http.Server{
		Handler: server,
	}

	go server.httpServer.Serve(server.listener)
}

func (server *ServerImpl) sendData(w http.ResponseWriter, rows [][]byte) error {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	header := make([]byte, 5)
	header[0] = 'D'
	dataLen := 0

	for _, data := range rows {
		dataLen = dataLen + len(data)
	}

	binary.BigEndian.PutUint32(header[1:], uint32(dataLen))
	_, err := w.Write(header)
	if err != nil {
		return err
	}
	for _, data := range rows {
		_, err = w.Write(data)
		if err != nil {
			return err
		}
	}
	return nil
}

func (server *ServerImpl) sendEOF(w http.ResponseWriter) {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	header := make([]byte, 5)

	header[0] = 'D'
	binary.BigEndian.PutUint32(header[1:], 0)
	_, e := w.Write(header[0:5])
	if e != nil {
		return
	}
}

func (server *ServerImpl) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	gplog.Debug("gpfdist: %s:%s %s", r.RemoteAddr, r.Method, r.URL.Path)
	if r.Method != "GET" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	gplog.Debug("gpfdist gets flow:%s", r.URL.Path)
	flow := server.GetFlow(r.URL.Path)
	if flow == nil {
		http.NotFound(w, r)
		return
	}

	w.Header()["X-GPFDIST-VERSION"] = []string{"GO 1.0"}
	w.Header()["X-GP-PROTO"] = []string{"1"}

	segid := r.Header.Get("X-GP-SEGMENT-ID")
	rowCnt := 0
	for {
		flowData := flow.Get(context.Background())
		if flowData == nil {
			break
		}
		rows := flowData.GetData()

		rowCnt += len(rows)
		if err := server.sendData(w, rows); err != nil {
			return
		}
	}

	gplog.Debug("gpfdist sent %d rows to %v", rowCnt, segid)
	gplog.Debug("gpfdist send EOF to %v", segid)
	server.sendEOF(w)
}
