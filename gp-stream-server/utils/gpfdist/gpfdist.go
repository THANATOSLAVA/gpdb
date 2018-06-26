package gpfdist

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"net"
	"net/http"
	"strings"

	"github.com/greenplum-db/gpss/utils/flow"
	"golang.org/x/net/context"

	"net/http/pprof"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type GpfdistServer struct {
	Flows               flow.FlowManager
	Prefix              string
	ListenAddress       string
	CertFile            string
	KeyFile             string
	CaFile              string
	GetHeaderFunc       func([]byte, []byte)
	GetHeaderLengthFunc func() int

	httpServer http.Server
	listener   net.Listener
}

func DefaultGetHeaderFunc([]byte, []byte) {

}

func DefaultGetHeaderLengthFunc() int {
	return 0
}

func (server *GpfdistServer) Stop() error {
	if server.listener != nil {
		defer server.listener.Close()
	}
	return server.httpServer.Shutdown(context.Background())
}

func (server *GpfdistServer) Start() {
	if server.GetHeaderFunc == nil {
		server.GetHeaderFunc = DefaultGetHeaderFunc
	}

	if server.GetHeaderLengthFunc == nil {
		server.GetHeaderLengthFunc = DefaultGetHeaderLengthFunc
	}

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
func (server *GpfdistServer) StartTLS() {
	if server.GetHeaderFunc == nil {
		server.GetHeaderFunc = DefaultGetHeaderFunc
	}

	if server.GetHeaderLengthFunc == nil {
		server.GetHeaderLengthFunc = DefaultGetHeaderLengthFunc
	}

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

func (server *GpfdistServer) sendData(w http.ResponseWriter, rows [][]byte) error {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	// protobuf magic: 4
	// protobuf length: 4
	headerLength := server.GetHeaderLengthFunc()
	header := make([]byte, 5+headerLength)

	for _, data := range rows {
		header[0] = 'D'
		binary.BigEndian.PutUint32(header[1:], uint32(len(data)+headerLength))
		server.GetHeaderFunc(data, header[5:])
		_, err := w.Write(header)
		if err != nil {
			return err
		}

		_, err = w.Write(data)
		if err != nil {
			return err
		}
	}
	return nil
}

func (server *GpfdistServer) sendEOF(w http.ResponseWriter) {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	// protobuf magic: 4
	// protobuf length: 4
	headerLength := server.GetHeaderLengthFunc()
	header := make([]byte, 5+headerLength)

	header[0] = 'D'
	binary.BigEndian.PutUint32(header[1:], 0)
	_, e := w.Write(header[0:5])
	if e != nil {
		return
	}
}

func (server *GpfdistServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/debug/pprof/") {
		if strings.HasPrefix(r.URL.Path, "/debug/pprof/profile") {
			pprof.Profile(w, r)
			return
		}
		pprof.Index(w, r)
		return
	}

	gplog.Debug("gpfdist: %s:%s %s", r.RemoteAddr, r.Method, r.URL.Path)
	if r.Method != "GET" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	Prefix := fmt.Sprintf("/%s/", server.Prefix)
	if !strings.HasPrefix(r.URL.Path, Prefix) {
		http.NotFound(w, r)
		return
	}

	key := r.URL.Path[len(Prefix):]
	flow := server.Flows.GetFlow(key)
	if flow == nil {
		http.NotFound(w, r)
		return
	}

	w.Header()["X-GPFDIST-VERSION"] = []string{"GO 1.0"}
	w.Header()["X-GP-PROTO"] = []string{"1"}

	segid := r.Header.Get("X-GP-SEGMENT-ID")
	rowCnt := 0
	for {
		rows := flow.Get()
		if rows == nil {
			break
		}

		rowCnt += len(rows)
		if err := server.sendData(w, rows); err != nil {
			return
		}
	}

	gplog.Debug("gpfdist sent %d rows to %v", rowCnt, segid)
	gplog.Debug("gpfdist send EOF to %v", segid)
	server.sendEOF(w)
}
