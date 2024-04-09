package gpfdist

import (
	"strconv"

	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pkg/errors"
	"github.com/valyala/fasthttp"
)

// Protocol0 is used to process gpdb segment write(POST) requests
type Protocol0 struct {
}

func (p *Protocol0) handle(session *WriteSession, ctx *fasthttp.RequestCtx) {
	ctx.Response.Header.DisableNormalizing()
	ctx.Response.Header.Add(HeaderGpfdistVersion, "GO 1.0")
	ctx.Response.Header.Add(HeaderProtocol, ProtocolV0)

	// gpdb segment should send POST request to us for protocol 0
	if !ctx.Request.Header.IsPost() {
		ctx.Error("Bad Request, invalid http method", fasthttp.StatusBadRequest)
		return
	}

	if writeRequest, err := p.readProtocolHeaders(&ctx.Request.Header); err != nil {
		session.Errorf("error read gpfdist protocol header, err:%v", err)
		ctx.Error(err.Error(), fasthttp.StatusBadRequest)
		return
	} else {
		if err = session.UpdateSession(writeRequest); err != nil {
			ctx.Error(err.Error(), fasthttp.StatusBadRequest)
			return
		}
	}

	body := ctx.Request.Body()
	if len(body) == 0 {
		return
	}

	data := &format.FData{}
	data.Write(body)

	output := session.GetOutput()
	switch out := output.(type) {
	case flow.PutFlow:
		if r := out.Put(session.GetContext(), &flow.DefaultFlowData{Data: []*format.FData{data}}); r < 0 {
			session.Errorf("error put flow data from gpfdist protocol handler...")
			ctx.Error("server error", fasthttp.StatusInternalServerError)
		}
	}
}

// readProtocolHeaders reads protocol headers into writeRequest and validates them
func (p *Protocol0) readProtocolHeaders(headers *fasthttp.RequestHeader) (writeRequest, error) {
	var err error
	var writeRequest writeRequest
	if writeRequest.done, err = p.getBooleanHeader(headers, HeaderWriteDone, false); err != nil {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s, err:%v", HeaderWriteDone, err)
	}

	if segmentId, err := p.getInt64Header(headers, HeaderSegmentId, -1); err != nil || segmentId < 0 {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s, err:%v", HeaderSegmentId, err)
	} else {
		writeRequest.segmentId = int(segmentId)
	}

	if segmentCount, err := p.getInt64Header(headers, HeaderSegmentCount, -1); err != nil || segmentCount < 0 {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s, err:%v", HeaderSegmentCount, err)
	} else {
		writeRequest.segmentCount = int(segmentCount)
	}

	if writeRequest.sequence, err = p.getInt64Header(headers, HeaderSequenceNumber, 0); err != nil || writeRequest.sequence < 0 {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s, err:%v", HeaderSequenceNumber, err)
	}

	// <transaction id, command id, scan count>
	if writeRequest.transactionId = string(headers.Peek(HeaderTransactionId)); writeRequest.transactionId == "" {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s", HeaderTransactionId)
	}
	if writeRequest.commandId = string(headers.Peek(HeaderCommandId)); writeRequest.commandId == "" {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s", HeaderCommandId)
	}
	if writeRequest.scanCounter = string(headers.Peek(HeaderScanCounter)); writeRequest.scanCounter == "" {
		return writeRequest, errors.Errorf("Bad Request, invalid header:%s", HeaderScanCounter)
	}
	return writeRequest, nil
}

// getBooleanHeader get the header with headerName and parse it to bool
func (p *Protocol0) getBooleanHeader(headers *fasthttp.RequestHeader, headerName string, defaultValue bool) (bool, error) {
	headerValue := string(headers.Peek(headerName))
	if headerValue == "" {
		return defaultValue, nil
	}
	return strconv.ParseBool(headerValue)
}

// getInt64Header get the header with headerName and parse it to int64
func (p *Protocol0) getInt64Header(headers *fasthttp.RequestHeader, headerName string, defaultValue int64) (int64, error) {
	headerValue := string(headers.Peek(headerName))
	if headerValue == "" {
		return defaultValue, nil
	}
	return strconv.ParseInt(headerValue, 10, 64)
}
