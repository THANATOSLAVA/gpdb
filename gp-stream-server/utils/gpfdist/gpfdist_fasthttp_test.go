// +build fasthttp

package gpfdist

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/valyala/fasthttp"
	"time"
)

var _ = Describe("Gpfdist", func() {
	var (
		ctrl *gomock.Controller
	)
	BeforeEach(func() {
		testhelper.SetupTestLogger()
		ctrl = gomock.NewController(T)
	})

	AfterEach(func() {
		ctrl.Finish()
	})
	Describe("Gpfdist handler", func() {
		Context("Handler", func() {
			It("Gpfdist handler should return bad request if method is not GET", func() {
				server := NewServer("127.0.0.1:8080")
				request := fasthttp.Request{}
				request.SetRequestURI("")
				request.Header.SetMethod("POST")
				ctx := &fasthttp.RequestCtx{
					Request: request,
				}
				server.(*ServerImpl).requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusBadRequest))
			})

			It("Flow not found", func() {
				server := NewServer("")
				fm := flow.NewMockGetFlow(ctrl)
				server.AddFlow("abc", "abc", fm)
				request := fasthttp.Request{}
				request.SetRequestURI("/abc/def")
				request.Header.SetMethod("GET")
				ctx := &fasthttp.RequestCtx{
					Request: request,
				}
				server.(*ServerImpl).requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})

			It("Success", func() {
				r := httptest.NewRecorder()
				server := NewServer("")

				content := "abc"
				data := [][]byte{
					[]byte(content),
				}
				flowData := &flow.DefaultFlowData{
					Data: data,
				}
				flow := flow.NewChannel(10 * time.Second)
				go func() {
					flow.Put(flowData, context.Background())
					flow.Close()
				}()
				server.AddFlow("abc", "def", flow)

				request := fasthttp.Request{}
				request.SetRequestURI("/abc/def")
				request.Header.SetMethod("GET")
				ctx := &fasthttp.RequestCtx{
					Request: request,
				}
				server.(*ServerImpl).requestHandler(ctx)
				body := ctx.Response.Body()

				Expect(body[0] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[1:5]) == uint32(len(content))).To(BeTrue())
				Expect(string(body[5:8])).To(Equal(content))
				Expect(body[8] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[9:13]) == 0).To(BeTrue())
				Expect(r.Code).To(Equal(http.StatusOK))
			})
		})
	})
})
