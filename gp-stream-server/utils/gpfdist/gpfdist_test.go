package gpfdist

import (
	"crypto/tls"
	"crypto/x509"
	"io/ioutil"
	"log"
	"net/http"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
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

				client := http.Client{
					Transport: &http.Transport{
						DisableKeepAlives: true,
					}}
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
				server.SetSSL("../../cert/server.crt", "../../cert/server.key", "../../cert/ca.crt")
				server.StartTLS()

				// Wait for http server to start
				time.Sleep(time.Second)

				certPool := x509.NewCertPool()
				ca, err := ioutil.ReadFile("../../cert/ca.crt")
				if err != nil {
					log.Panicf("could not read ca file for gpfdist: %v", err.Error())
				}
				if ok := certPool.AppendCertsFromPEM(ca); !ok {
					log.Panicf("could not append ca for gpfdist")
				}

				transport := &http.Transport{
					DisableKeepAlives: true,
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
})
