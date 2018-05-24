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

	"net/http/pprof"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type ChannelMap interface {
	GetChannel(key string) (<-chan [][]byte, bool)
}

type GpfdistServer struct {
	ChannelMap          ChannelMap
	Prefix              string
	ListenAddress       string
	CertFile            string
	KeyFile             string
	CaFile              string
	GetHeaderFunc       func([]byte, []byte)
	GetHeaderLengthFunc func() int

	httpServer http.Server
}

func DefaultGetHeaderFunc([]byte, []byte) {

}

func DefaultGetHeaderLengthFunc() int {
	return 0
}

func (server *GpfdistServer) Stop() error {
	return server.httpServer.Shutdown(nil)
}

func (server *GpfdistServer) Start() {
	if server.GetHeaderFunc == nil {
		server.GetHeaderFunc = DefaultGetHeaderFunc
	}

	if server.GetHeaderLengthFunc == nil {
		server.GetHeaderLengthFunc = DefaultGetHeaderLengthFunc
	}

	lis, err := net.Listen("tcp", server.ListenAddress)
	gplog.FatalOnError(err, "Listen fail")

	server.httpServer = http.Server{
		Handler: server,
	}

	go server.httpServer.Serve(lis)
}
func (server *GpfdistServer) StartTLS() {
	if server.GetHeaderFunc == nil {
		server.GetHeaderFunc = DefaultGetHeaderFunc
	}

	if server.GetHeaderLengthFunc == nil {
		server.GetHeaderLengthFunc = DefaultGetHeaderLengthFunc
	}

	var lis net.Listener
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
	lis, err = tls.Listen("tcp", server.ListenAddress, tlsConfig)
	gplog.FatalOnError(err, "Listen fail")

	server.httpServer = http.Server{
		Handler: server,
	}

	go server.httpServer.Serve(lis)
}

func (server *GpfdistServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/debug/pprof/") {
		pprof.Index(w, r)
		return
	}

	gplog.Info("gpfdist: %s:%s %s", r.RemoteAddr, r.Method, r.URL.Path)
	if r.Method != "GET" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	segid := r.Header.Get("X-GP-SEGMENT-ID")
	Prefix := fmt.Sprintf("/%s/", server.Prefix)
	if strings.HasPrefix(r.URL.Path, Prefix) {
		key := r.URL.Path[len(Prefix):]
		if server.ChannelMap == nil {
			http.NotFound(w, r)
		}

		c, isFind := server.ChannelMap.GetChannel(key)
		if !isFind {
			http.NotFound(w, r)
		} else {
			w.Header()["X-GPFDIST-VERSION"] = []string{"GO 1.0"}
			w.Header()["X-GP-PROTO"] = []string{"1"}

			// gpfdist meta 'D': 1
			// gpfdist length: 4
			// protobuf magic: 4
			// protobuf length: 4
			headerLength := server.GetHeaderLengthFunc()
			header := make([]byte, 5+headerLength)
			for rows := range c {
				for _, data := range rows {
					header[0] = 'D'
					binary.BigEndian.PutUint32(header[1:], uint32(len(data)+headerLength))
					server.GetHeaderFunc(data, header[5:])
					_, e := w.Write(header)
					if e != nil {
						http.Error(w, e.Error(), http.StatusInternalServerError)
						return
					}

					_, e = w.Write(data)
					if e != nil {
						http.Error(w, e.Error(), http.StatusInternalServerError)
						return
					}

					gplog.Debug("sent data to %v, %v, %v", segid, string(header), string(data))
				}
			}
			header[0] = 'D'
			gplog.Debug("gpfdist finish")
			binary.BigEndian.PutUint32(header[1:], 0)
			_, e := w.Write(header[0:5])
			if e != nil {
				http.Error(w, e.Error(), http.StatusInternalServerError)
				return
			}
		}
	} else {
		http.NotFound(w, r)
	}
}
