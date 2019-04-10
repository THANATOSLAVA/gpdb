package gpfdist

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io/ioutil"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"time"

	gomock "github.com/golang/mock/gomock"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/flow"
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
	Describe("Gpfdist server", func() {
		Context("Server", func() {
			It("Start gpfdist server, send http request, and shut down", func() {
				server := NewServer("127.0.0.1:8080")
				server.Start()

				// Wait for http server to start
				time.Sleep(time.Second)

				client := http.Client{}
				resp, err := client.Get("http://127.0.0.1:8080/")
				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
				err = server.Stop()
				Expect(err).To(BeNil())
			})

			It("Start two gpfdist server on same port, one will fail", func() {
				server1 := NewServer("127.0.0.1:8080")
				server2 := NewServer("127.0.0.1:8080")

				var e interface{}
				f := func() {
					defer func() {
						e = recover()
					}()

					server1.Start()
					time.Sleep(time.Second)
					server2.Start()
				}

				f()

				server1.Stop()
				server2.Stop()
				Expect(e).ToNot(BeNil())
			})
		})

		Context("Server TLS", func() {
			It("Start gpfdist server, send http request, and shut down. Using correct keys and certs.", func() {
				server := NewServer("127.0.0.1:8080")
				server.SetSSL("./cert/server.crt", "./cert/server.key", "./cert/ca.crt")
				server.StartTLS()

				// Wait for http server to start
				time.Sleep(time.Second)

				certPool := x509.NewCertPool()
				ca, err := ioutil.ReadFile("./cert/ca.crt")
				if err != nil {
					log.Panicf("could not read ca file for gpfdist: %v", err.Error())
				}
				if ok := certPool.AppendCertsFromPEM(ca); !ok {
					log.Panicf("could not append ca for gpfdist")
				}

				transport := &http.Transport{
					TLSClientConfig: &tls.Config{
						RootCAs:    certPool,
						ServerName: "gpss_s",
					},
					//TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
				}
				client := http.Client{Transport: transport}
				resp, err := client.Get("https://127.0.0.1:8080/")
				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
				err = server.Stop()
				Expect(err).To(BeNil())
			})
		})
	})
	Describe("Gpfdist handler", func() {
		Context("Handler", func() {
			It("Gpfdist handler should return bad request if method is not GET", func() {
				r := httptest.NewRecorder()
				server := NewServer("127.0.0.1:8080")
				server.ServeHTTP(r, &http.Request{
					Method:     "POST",
					URL:        &url.URL{},
					RemoteAddr: "",
				})

				Expect(r.Code).To(Equal(http.StatusBadRequest))
			})

			It("Flow not found", func() {
				r := httptest.NewRecorder()
				server := NewServer("")
				fm := flow.NewMockFlow(ctrl)
				server.AddFlow("abc", "abc", fm)
				server.ServeHTTP(r, &http.Request{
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
				throttle := flow.NewThrottle(1, 0)
				throttle.Open()
				go func() {
					throttle.Put(data)
				}()
				server.AddFlow("abc", "def", throttle)

				server.ServeHTTP(r, &http.Request{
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
