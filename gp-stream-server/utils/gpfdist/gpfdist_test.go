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
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/pivotal/gp-stream-server/utils/flow"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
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
				server := GpfdistServer{
					Prefix:        "test",
					ListenAddress: "127.0.0.1:8080",
				}
				server.Start()

				// Wait for http server to start
				time.Sleep(time.Second)

				client := http.Client{}
				resp, err := client.Get("http://127.0.0.1:8080/")
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
				err = server.Stop()
				Expect(err).To(BeNil())
			})

			It("Start two gpfdist server on same port, one will fail", func() {
				server1 := GpfdistServer{
					Prefix:        "test",
					ListenAddress: "127.0.0.1:8080",
				}

				server2 := GpfdistServer{
					Prefix:        "test",
					ListenAddress: "127.0.0.1:8080",
				}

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
				server := GpfdistServer{
					Prefix:        "test",
					ListenAddress: "127.0.0.1:8080",
					CertFile:      "./cert/server.crt",
					KeyFile:       "./cert/server.key",
					CaFile:        "./cert/ca.crt",
				}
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
				server := &GpfdistServer{}
				server.ServeHTTP(r, &http.Request{
					Method:     "POST",
					URL:        &url.URL{},
					RemoteAddr: "",
				})

				Expect(r.Code).To(Equal(http.StatusBadRequest))
			})

			It("Prefix not match", func() {
				r := httptest.NewRecorder()
				server := &GpfdistServer{
					Prefix: "abc",
				}

				server.ServeHTTP(r, &http.Request{
					Method: "GET",
					URL: &url.URL{
						Path: "/xyz/def",
					},
					RemoteAddr: "",
				})

				Expect(r.Code).To(Equal(http.StatusNotFound))
			})

			It("Flow not found", func() {
				cm := flow.NewMockFlowManager(ctrl)
				r := httptest.NewRecorder()
				server := &GpfdistServer{
					Flows:  cm,
					Prefix: "abc",
				}

				cm.EXPECT().GetFlow("def").Return(nil)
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
				cm := flow.NewMockFlowManager(ctrl)
				r := httptest.NewRecorder()
				server := &GpfdistServer{
					Flows:  cm,
					Prefix: "abc",
					GetHeaderLengthFunc: func() int {
						return 1
					},
					GetHeaderFunc: func(data []byte, header []byte) {
						header[0] = 'x'
					},
				}

				content := "abc"
				data := [][]byte{
					[]byte(content),
				}
				throttle := flow.NewThrottle(4, 0, 4)
				throttle.Open()
				go func() {
					throttle.Put(data)
				}()

				cm.EXPECT().GetFlow("def").Return(throttle)
				server.ServeHTTP(r, &http.Request{
					Method: "GET",
					URL: &url.URL{
						Path: "/abc/def",
					},
					RemoteAddr: "",
				})

				body := r.Body.Bytes()

				Expect(body[0] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[1:5]) == 4).To(BeTrue())
				Expect(body[5] == 'x').To(BeTrue())
				Expect(string(body[6:9])).To(Equal(content))
				Expect(body[9] == 'D').To(BeTrue())
				Expect(binary.BigEndian.Uint32(body[10:14]) == 0).To(BeTrue())
				Expect(r.Code).To(Equal(http.StatusOK))
			})
		})
	})
})
