package gpfdist

import (
	"bufio"
	"context"
	"encoding/binary"
	"time"

	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/valyala/fasthttp"
)

const (
	S3_URL_Prefix = "s3parameters/"
	S3_Req_Header = "S3_Param_Req"
)

// Protocol1 is used to process gpdb segment read(GET) requests
type Protocol1 struct {
}

func (p *Protocol1) handle(session *ReadSession, ctx *fasthttp.RequestCtx) {
	ctx.Response.Header.DisableNormalizing()
	ctx.Response.Header.Add(HeaderGpfdistVersion, "GO 1.0")
	ctx.Response.Header.Add(HeaderProtocol, ProtocolV1)

	// gpdb segment should send GET request to us for protocol 1
	if !ctx.Request.Header.IsGet() {
		ctx.Error("Bad Request", fasthttp.StatusBadRequest)
		return
	}

	input := session.GetInput()
	if input == nil {
		session.Errorf("session:%v has no valid input", session.Key())
		ctx.NotFound()
		return
	}

	switch in := input.(type) {
	case string:
		ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
			if _, err := w.Write([]byte(in)); err != nil {
				return
			}
		})
	case flow.GetFlow:
		metric := session.Metric()
		ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
			for {
				start := time.Now()
				flowData := in.Get(context.Background())
				if flowData == nil {
					break
				}
				metric.AddWaitUpstream(time.Since(start))
				err := p.sendData(w, flowData)
				metric.AddLatency(flowData)
				flowData.Free()
				if err != nil {
					return
				}
			}
			p.sendEOF(w)
		})
	}
}

func (p *Protocol1) sendDataRow(w *bufio.Writer, data []byte, filename string) (err error) {
	// gpfdist filename 'F': 1
	// gpfdist filename size: 4
	// gpfdist filename: n
	lenFilename := len(filename)
	if lenFilename > 0 {
		buf := make([]byte, 5+lenFilename)
		buf[0] = MessageTypeFileName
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
	for start := 0; start < total; start += ProtocolPartLimit {
		part := ProtocolPartLimit
		if total-start < ProtocolPartLimit {
			part = total - start
		}
		header := make([]byte, 5)
		header[0] = MessageTypeData
		binary.BigEndian.PutUint32(header[1:], uint32(part))
		if _, err = w.Write(header); err != nil {
			break
		}
		if _, err = w.Write(data[start : start+part]); err != nil {
			break
		}
	}
	return
}

func (p *Protocol1) sendData(w *bufio.Writer, data flow.FlowData) (err error) {
	rows := data.GetData()
	for _, r := range rows {
		if err = p.sendDataRow(w, r.Bytes(), r.Info()); err != nil {
			break
		}
	}
	return
}

func (p *Protocol1) sendEOF(w *bufio.Writer) {
	// gpfdist meta 'D': 1
	// gpfdist length: 4
	header := make([]byte, 5)
	header[0] = MessageTypeData
	binary.BigEndian.PutUint32(header[1:], 0)
	if _, e := w.Write(header[0:5]); e != nil {
		return
	}
}
