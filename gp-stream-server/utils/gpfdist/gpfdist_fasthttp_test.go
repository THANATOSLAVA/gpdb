package gpfdist

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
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
			It("Gpfdist handler should return bad request if method is not GET", func() {
				server := NewServer("127.0.0.1:8080")
				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("")
				ctx.Request.Header.SetMethod("POST")
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusBadRequest))
			})

			It("Flow not found", func() {
				server := NewServer("")
				fm := mock.NewMockGetFlow(ctrl)
				server.Add("abc", "abc", fm)
				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("/abc/def")
				ctx.Request.Header.SetMethod("GET")
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})

			It("Success", func() {
				r := httptest.NewRecorder()
				server := NewServer("")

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
				server.Add("abc", "def", flow)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("/abc/def")
				ctx.Request.Header.SetMethod("GET")
				server.requestHandler(ctx)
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

				server.Delete("abc", "def")
			})

			It("Success, large row data", func() {
				listenAddr := "127.0.0.1:8080"
				server := NewServer(listenAddr)
				_ = server.Start()
				defer func() {
					_ = server.Stop()
				}()
				numParts := 2
				remain := 10

				total := numParts*gpfdistProtocolPartLimit + remain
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
				server.Add("abc", "def", flow)
				go func() {
					flow.Put(timeoutCtx, flowData)
					flow.Close()
				}()

				c := http.Client{}
				resp, err := c.Get("http://127.0.0.1:8080/abc/def")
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
					Expect(l).To(Equal(uint32(gpfdistProtocolPartLimit)))
					offset += 5 + gpfdistProtocolPartLimit
				}

				Expect(result[offset] == 'D').To(BeTrue())
				l := binary.BigEndian.Uint32(result[offset+1 : offset+5])
				Expect(l).To(Equal(uint32(remain)))
			})
		})
		Context("S3 handler", func() {
			content := "S3 param content"
			contentPath := fmt.Sprintf("/%s%s", S3_URL_Prefix, "abc")

			It("Gpfdist test S3 param with header", func() {
				server := NewServer("127.0.0.1:8080")
				server.AddContent(contentPath, content)
				defer server.DeleteContent(contentPath)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI(contentPath)
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.SetBytesV(S3_Req_Header, []byte("true"))
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusOK))
				Expect(string(ctx.Response.Body())).To(Equal(content))
			})
			It("Gpfdist test S3 param without header", func() {
				server := NewServer("127.0.0.1:8080")
				server.AddContent(contentPath, content)
				defer server.DeleteContent(contentPath)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI(contentPath)
				ctx.Request.Header.SetMethod("GET")
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})
			It("Gpfdist test S3 param bad url", func() {
				server := NewServer("127.0.0.1:8080")
				server.AddContent(contentPath, content)
				defer server.DeleteContent(contentPath)

				ctx := &fasthttp.RequestCtx{}
				ctx.Request.SetRequestURI("127.0.0.1:8080")
				ctx.Request.Header.SetMethod("GET")
				ctx.Request.Header.SetBytesV(S3_Req_Header, []byte("true"))
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})
			It("Success, S3 param", func() {
				listenAddr := "127.0.0.1:8080"
				server := NewServer(listenAddr)
				_ = server.Start()
				defer func() {
					_ = server.Stop()
				}()

				server.AddContent(contentPath, content)
				defer server.DeleteContent(contentPath)

				client := http.Client{}
				req, _ := http.NewRequest("GET", fmt.Sprintf("%s%s", "http://127.0.0.1:8080", contentPath), nil)
				req.Header.Add(S3_Req_Header, "true")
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
})
