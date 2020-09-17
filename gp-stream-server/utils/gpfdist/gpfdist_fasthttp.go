package gpfdist

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"fmt"
	"io/ioutil"
	"net"
	"sync"
	"unsafe"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/valyala/fasthttp"
)

const (
	// gpfdistProtocolPartLimit is the max transfer size for single data block.
	// The theoretical limit is 2GB due to 32 bits signed length.
	// Just use 1MB as a practical number here. If a single RowData is greater
	// than this, it will be splitted into multiple data blocks.
	gpfdistProtocolPartLimit = 1 * 1024 * 1024
)

func bytes2string(bs []byte) string {
	return *(*string)(unsafe.Pointer(&bs))
}

type Server struct {
	ListenAddress string
	CertFile      string
	KeyFile       string
	CaFile        string

	fserver *fasthttp.Server

	flowManager map[string]flow.GetFlow
	flowLock    sync.Mutex
}

func NewServer(ListenAddress string) *Server {
	return &Server{
		flowManager:   make(map[string]flow.GetFlow),
		ListenAddress: ListenAddress,
	}
}

func (server *Server) SetSSL(CertFile string, KeyFile string, CaFile string) {
	server.CertFile = CertFile
	server.KeyFile = KeyFile
	server.CaFile = CaFile
}

func (server *Server) Add(prefix string, key string, flow flow.GetFlow) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	fullkey := fmt.Sprintf("/%s/%s", prefix, key)
	server.flowManager[fullkey] = flow
}

func (server *Server) Get(fullkey string) flow.GetFlow {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	flow, ok := server.flowManager[fullkey]
	if !ok {
		return nil
	}
	return flow
}

func (server *Server) Delete(prefix string, key string) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	fullkey := fmt.Sprintf("/%s/%s", prefix, key)
	delete(server.flowManager, fullkey)
}

func (server *Server) Stop() error {
	return server.fserver.Shutdown()
}

func (server *Server) Start() (err error) {
	if server.fserver == nil {
		server.fserver = &fasthttp.Server{
			Handler: server.requestHandler,
		}
	}

	listener, err := net.Listen("tcp", server.ListenAddress)
	if nil != err {
		err = util.ErrWrap(err, "listen fail")
		return
	}
	gpss.Glogger.Infof("gpfdist listening on %s", server.ListenAddress)

	go func() {
		err := server.fserver.Serve(listener)
		// The error could be caused by the Shutdown call.
		gpss.Glogger.Debugf("gpfdist http serve fails with error: %v+", err)
	}()
	return
}

// StartTLS starts a tls server
func (server *Server) StartTLS() (err error) {
	if server.fserver == nil {
		server.fserver = &fasthttp.Server{
			Handler: server.requestHandler,
		}
	}

	cert, err := tls.LoadX509KeyPair(server.CertFile, server.KeyFile)
	if nil != err {
		err = util.ErrWrap(err, "could not load TLS keys for gpfdist")
		return
	}
	certPool := x509.NewCertPool()
	ca, err := ioutil.ReadFile(server.CaFile)
	if nil != err {
		err = util.ErrWrap(err, "could not ca file for gpfdist")
		return
	}

	if ok := certPool.AppendCertsFromPEM(ca); !ok {
		err = errors.New("could not append ca for gpfdist")
		return
	}
	tlsConfig := &tls.Config{
		ClientAuth:   tls.NoClientCert,
		Certificates: []tls.Certificate{cert},
		ClientCAs:    certPool,
	}
	listener, err := tls.Listen("tcp", server.ListenAddress, tlsConfig)
	if nil != err {
		err = util.ErrWrap(err, "listen fail")
		return
	}

	gpss.Glogger.Infof("gpfdist listening on %s", server.ListenAddress)

	go func() {
		err := server.fserver.Serve(listener)
		// The error could be caused by the Shutdown call.
		gpss.Glogger.Debugf("gpfdist http serve fails with error: %v+", err)
	}()
	return
}
func (server *Server) sendDataRow(w *bufio.Writer, data []byte) (err error) {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	total := len(data)
	for start := 0; start < total; start += gpfdistProtocolPartLimit {
		part := gpfdistProtocolPartLimit
		if total-start < gpfdistProtocolPartLimit {
			part = total - start
		}
		header := make([]byte, 5)
		header[0] = 'D'
		binary.BigEndian.PutUint32(header[1:], uint32(part))
		_, err = w.Write(header)
		if err != nil {
			break
		}
		_, err = w.Write(data[start : start+part])
		if err != nil {
			break
		}
	}

	return
}
func (server *Server) sendData(w *bufio.Writer, rows []*format.FData) (err error) {
	for _, r := range rows {
		err = server.sendDataRow(w, r.Bytes())
		if err != nil {
			break
		}
	}
	batchFree(rows)
	return
}

// batchFree frees the slice of fdata
func batchFree(fdatas []*format.FData) {
	for _, fdata := range fdatas {
		fdata.Free()
	}
}

func (server *Server) sendEOF(w *bufio.Writer) {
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

func (server *Server) requestHandler(ctx *fasthttp.RequestCtx) {
	if !ctx.Request.Header.IsGet() {
		ctx.Error("Bad Request", fasthttp.StatusBadRequest)
		return
	}

	flow := server.Get(bytes2string(ctx.Path()))
	if flow == nil {
		ctx.NotFound()
		return
	}

	ctx.Response.Header.DisableNormalizing()
	ctx.Response.Header.Add("X-GPFDIST-VERSION", "GO 1.0")
	ctx.Response.Header.Add("X-GP-PROTO", "1")
	segid := ctx.Request.Header.Peek("X-GP-SEGMENT-ID")
	rowCnt := 0

	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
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
		gpss.Glogger.Debugf("gpfdist sent %d rows to seg %v", rowCnt, string(segid))
		gpss.Glogger.Debugf("gpfdist sent EOF to seg %s", string(segid))
		server.sendEOF(w)
	})
}
