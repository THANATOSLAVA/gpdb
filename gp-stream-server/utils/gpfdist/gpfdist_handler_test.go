// +build !fasthttp

package gpfdist

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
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
				r := httptest.NewRecorder()
				server := NewServer("127.0.0.1:8080")
				server.(*ServerImpl).ServeHTTP(r, &http.Request{
					Method:     "POST",
					URL:        &url.URL{},
					RemoteAddr: "",
				})

				Expect(r.Code).To(Equal(http.StatusBadRequest))
			})

			It("Flow not found", func() {
				r := httptest.NewRecorder()
				server := NewServer("")
				fm := flow.NewMockGetFlow(ctrl)
				server.AddFlow("abc", "abc", fm)
				server.(*ServerImpl).ServeHTTP(r, &http.Request{
					Method: "GET",
					URL: &url.URL{
						Path: "/abc/def",
					},
					RemoteAddr: "",
				})

				Expect(r.Code).To(Equal(http.StatusNotFound))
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

				server.(*ServerImpl).ServeHTTP(r, &http.Request{
					Method: "GET",
					URL: &url.URL{
						Path: "/abc/def",
					},
					RemoteAddr: "",
				})

				body := r.Body.Bytes()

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
