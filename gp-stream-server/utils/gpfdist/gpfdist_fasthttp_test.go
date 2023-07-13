package gpfdist_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"io"
	"io/ioutil"
	"net/http"
	"net/http/httptest"

	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/valyala/fasthttp"
)

var _ = Describe("Gpfdist", func() {
	var (
		ctrl *gomock.Controller
	)
	BeforeEach(func() {
		ctrl = gomock.NewController(T)
	})

	AfterEach(func() {
		ctrl.Finish()
	})
	Describe("Gpfdist handler", func() {
		Context("Gpfdist Handler", func() {
			It("Session not found", func() {
				server := gpfdist.NewServer("")
				fm := mock.NewMockGetFlow(ctrl)
				session := gpfdist.NewReadSession("/abc/abc")
				session.SetInput(fm)
				server.SessionAttach(session)
				defer server.SessionDetach("/abc/abc")
				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("/abc/def")
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				server.(*gpfdist.ServerImpl).RequestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})

			It("Input not found", func() {
				server := gpfdist.NewServer("")
				session := gpfdist.NewReadSession("/abc/abc")
				server.SessionAttach(session)
				defer server.SessionDetach("/abc/abc")
				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("/abc/def")
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				server.(*gpfdist.ServerImpl).RequestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})

			It("Success", func() {
				r := httptest.NewRecorder()
				server := gpfdist.NewServer("")

				content := "abc"
				var dataLen int
				filename := "test"
				data := []*format.FData{
					format.NewTestFDataWithInfo([]byte(content), filename),
				}
				for _, d := range data {
					dataLen += d.Len()
				}
				flowData := &flow.DefaultFlowData{
					Data: data,
				}
				timeoutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				flow := flow.NewChannel()
				flow.Open()
				go func() {
					flow.Put(timeoutCtx, flowData)
					flow.Close()
				}()
				session := gpfdist.NewReadSession("/abc/def")
				session.SetInput(flow)
				server.SessionAttach(session)
				defer server.SessionDetach("/abc/def")

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("/abc/def")
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				server.(*gpfdist.ServerImpl).RequestHandler(ctx)
				body := ctx.Response.Body()

				Expect(body[0] == 'F').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[1:5])).To(Equal(uint32(len(filename))))
				Expect(string(body[5 : 5+len(filename)])).To(Equal(filename))

				body = body[5+len(filename):]
				Expect(body[0] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[1:5])).To(Equal(uint32(dataLen)))
				// TODO the test logic should be compatible with magic string
				lastStart := 5 + dataLen
				Expect(body[lastStart]).To(Equal(byte('D')))
				Expect(binary.BigEndian.Uint32(body[lastStart+1 : lastStart+5])).To(BeZero())
				Expect(r.Code).To(Equal(http.StatusOK))
			})

			It("Success, large row data", func() {
				listenAddr := "127.0.0.1:8080"
				server := gpfdist.NewServer(listenAddr)
				_ = server.Start(nil)
				defer func() {
					_ = server.Stop()
				}()
				numParts := 2
				remain := 10

				total := numParts*gpfdist.ProtocolPartLimit + remain
				content := make([]byte, total)
				flowData := &flow.DefaultFlowData{
					Data: []*format.FData{
						format.NewTestFData(content),
					},
				}
				timeoutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				flow := flow.NewChannel()
				flow.Open()

				session := gpfdist.NewReadSession("/abc/def")
				session.SetInput(flow)
				server.SessionAttach(session)
				defer server.SessionDetach("/abc/def")

				go func() {
					flow.Put(timeoutCtx, flowData)
					flow.Close()
				}()

				c := http.Client{}
				req, _ := http.NewRequest("GET", "http://127.0.0.1:8080/abc/def", nil)
				req.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				resp, err := c.Do(req)

				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusOK))
				buf := &bytes.Buffer{}
				_, _ = io.Copy(buf, resp.Body)
				// Must close idle connections, otherwise server.Stop will hang
				c.CloseIdleConnections()
				// content is splitted into (numParts+1) parts,
				// each with 5 bytes header
				// 5 bytes eof at the end
				Expect(buf.Len()).To(Equal(total + 5*(numParts+1) + 5))
				result := buf.Bytes()
				offset := 0
				for i := 0; i < numParts; i++ {
					Expect(result[offset] == 'D').To(BeTrue())
					l := binary.BigEndian.Uint32(result[offset+1 : offset+5])
					Expect(l).To(Equal(uint32(gpfdist.ProtocolPartLimit)))
					offset += 5 + gpfdist.ProtocolPartLimit
				}

				Expect(result[offset] == 'D').To(BeTrue())
				l := binary.BigEndian.Uint32(result[offset+1 : offset+5])
				Expect(l).To(Equal(uint32(remain)))
			})
		})
		Context("S3 handler", func() {
			content := "S3 param content"
			contentPath := fmt.Sprintf("/%s%s", gpfdist.S3_URL_Prefix, "abc")

			It("Gpfdist test S3 param with header", func() {
				server := gpfdist.NewServer("127.0.0.1:8080")

				session := gpfdist.NewReadSession(contentPath)
				session.SetInput(content)
				server.SessionAttach(session)
				defer server.SessionDetach(contentPath)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI(contentPath)
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				ctx.Request.Header.SetBytesV(gpfdist.S3_Req_Header, []byte("true"))
				server.(*gpfdist.ServerImpl).RequestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusOK))
				Expect(string(ctx.Response.Body())).To(Equal(content))
			})
			It("Gpfdist test S3 param bad url", func() {
				server := gpfdist.NewServer("127.0.0.1:8080")

				session := gpfdist.NewReadSession(contentPath)
				session.SetInput(content)
				server.SessionAttach(session)
				defer server.SessionDetach(contentPath)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("127.0.0.1:8080")
				ctx.Request.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.SetBytesV(gpfdist.S3_Req_Header, []byte("true"))
				server.(*gpfdist.ServerImpl).RequestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})
			It("Success, S3 param", func() {
				listenAddr := "127.0.0.1:8080"
				server := gpfdist.NewServer(listenAddr)
				_ = server.Start(nil)
				defer func() {
					_ = server.Stop()
				}()

				session := gpfdist.NewReadSession(contentPath)
				session.SetInput(content)
				server.SessionAttach(session)
				defer server.SessionDetach(contentPath)

				client := http.Client{}
				req, _ := http.NewRequest("GET", fmt.Sprintf("%s%s", "http://127.0.0.1:8080", contentPath), nil)
				req.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				req.Header.Add(gpfdist.S3_Req_Header, "true")
				resp, err := client.Do(req)
				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusOK))

				body, _ := ioutil.ReadAll(resp.Body)
				fmt.Println(string(body))
				// Must close idle connections, otherwise server.Stop will hang
				client.CloseIdleConnections()

				Expect(len(body)).To(Equal(len(content)))
				Expect(string(body)).To(Equal(content))
			})
		})
	})
	Describe("Session simple operation", func() {
		It("", func() {
			server := gpfdist.NewServer("127.0.0.1:8080")
			session := gpfdist.NewReadSession("key")
			server.SessionAttach(session)
			// will trigger a warning log
			server.SessionAttach(session)
			server.SessionDetach("key1")
			s1, ok := server.SessionAlreadyAttached("key")
			Expect(ok).To(BeTrue())
			Expect(s1).To(Equal(session))
			server.SessionDetach("key")
		})
	})
})
