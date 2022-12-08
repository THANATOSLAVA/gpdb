package gpfdist

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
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
	S3_URL_Prefix            = "s3parameters/"
	S3_Req_Header            = "S3_Param_Req"
)

func bytes2string(bs []byte) string {
	return *(*string)(unsafe.Pointer(&bs))
}

type Server struct {
	ListenAddress string
	sc            *tls.Config

	fserver *fasthttp.Server

	flowManager map[string]flow.GetFlow
	contentflow map[string]string
	flowLock    sync.Mutex
}

func NewServer(ListenAddress string) *Server {
	return &Server{
		flowManager:   make(map[string]flow.GetFlow),
		contentflow:   make(map[string]string),
		ListenAddress: ListenAddress,
	}
}

func (server *Server) SetSSL(sc *tls.Config) {
	server.sc = sc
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
func (server *Server) AddContent(key string, content string) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	server.contentflow[key] = content
}
func (server *Server) GetContent(key string) string {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	content, ok := server.contentflow[key]
	if !ok {
		return ""
	}
	return content
}
func (server *Server) DeleteContent(key string) {
	server.flowLock.Lock()
	defer server.flowLock.Unlock()
	delete(server.contentflow, key)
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

	listener, err := tls.Listen("tcp", server.ListenAddress, server.sc)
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
func (server *Server) sendDataRow(w *bufio.Writer, data []byte, filename string) (err error) {
	// gpfdist filename 'F': 1
	// gpfdist filename size: 4
	// gpfdist filename: n
	lenFilename := len(filename)
	if lenFilename > 0 {
		buf := make([]byte, 5+lenFilename)
		buf[0] = 'F'
		binary.BigEndian.PutUint32(buf[1:], uint32(lenFilename))
		copy(buf[5:], filename)
		_, err = w.Write(buf)
		if err != nil {
			return
		}
	}

	// Multiple data stream, each up to gpfdistProtocolPartLimit bytes.
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	// gpfdist data: n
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
func (server *Server) sendData(w *bufio.Writer, data flow.FlowData) (err error) {
	rows := data.GetData()
	for _, r := range rows {
		err = server.sendDataRow(w, r.Bytes(), r.Info())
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

	path := bytes2string(ctx.Path())
	s3Header := ctx.Request.Header.Peek(S3_Req_Header)
	if s3Header != nil {
		server.sendS3Param(ctx, path)
		return
	}

	flow := server.Get(path)
	if flow == nil {
		ctx.NotFound()
		return
	}

	ctx.Response.Header.DisableNormalizing()
	ctx.Response.Header.Add("X-GPFDIST-VERSION", "GO 1.0")
	ctx.Response.Header.Add("X-GP-PROTO", "1")
	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
		for {
			flowData := flow.Get(context.Background())
			if flowData == nil {
				break
			}
			if err := server.sendData(w, flowData); err != nil {
				return
			}
		}
		server.sendEOF(w)
	})
}

func (server *Server) sendS3Param(ctx *fasthttp.RequestCtx, path string) {
	content := server.GetContent(path)
	if content == "" {
		ctx.NotFound()
		return
	}
	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
		if _, err := w.Write([]byte(content)); err != nil {
			return
		}
	})
}
