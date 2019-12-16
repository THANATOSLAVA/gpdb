package gpfdist

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"

	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/valyala/fasthttp"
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
				server.requestHandler(ctx)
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
				server.requestHandler(ctx)
				Expect(ctx.Response.StatusCode()).To(Equal(fasthttp.StatusNotFound))
			})

			It("Success", func() {
				r := httptest.NewRecorder()
				server := NewServer("")

				content := "abc"
				var dataLen int
				data := []*format.FData{
					format.NewTestFData([]byte(content)),
				}
				for _, d := range data {
					dataLen += d.Len()
				}
				flowData := &flow.DefaultFlowData{
					Data: data,
				}
				timeoutCtx, _ := context.WithTimeout(context.Background(), 10*time.Second)
				flow := flow.NewChannel()
				flow.Open()
				go func() {
					flow.Put(flowData, timeoutCtx)
					flow.Close()
				}()
				server.AddFlow("abc", "def", flow)

				request := fasthttp.Request{}
				request.SetRequestURI("/abc/def")
				request.Header.SetMethod("GET")
				ctx := &fasthttp.RequestCtx{
					Request: request,
					// FIXME: request shoud not be copied as descripted in fasthttp.noCopy
				}
				server.requestHandler(ctx)
				body := ctx.Response.Body()

				Expect(body[0] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[1:5])).To(Equal(uint32(dataLen)))
				// TODO the test logic should be compatible with magic string
				lastStart := 5 + dataLen
				Expect(body[lastStart]).To(Equal(byte('D')))
				Expect(binary.BigEndian.Uint32(body[lastStart+1 : lastStart+5])).To(BeZero())
				Expect(r.Code).To(Equal(http.StatusOK))
			})
		})
	})
})
