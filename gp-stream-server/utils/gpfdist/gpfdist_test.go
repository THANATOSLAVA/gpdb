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
	"github.com/pivotal/gp-stream-server/common"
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
	Describe("Gpfdist server", func() {
		Context("Server", func() {
			It("Start gpfdist server, send http request, and shut down", func() {
				server := NewServer("127.0.0.1:8080")
				Expect(server.Start()).To(BeNil())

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
				Expect(server1.Start()).To(BeNil())
				time.Sleep(time.Second)
				Expect(server2.Start()).NotTo(BeNil())
				Expect(server1.Stop()).To(BeNil())
				Expect(server2.Stop()).To(BeNil())
			})
		})

		Context("Server TLS", func() {
			It("Start gpfdist server, send http request, and shut down. Using correct keys and certs.", func() {
				server := NewServer("127.0.0.1:8080")
				config := common.SSLConfig{
					CertFile: "../../cert/server.crt",
					KeyFile:  "../../cert/server.key",
					CAFile:   "../../cert/ca.crt",
				}
				server.SetSSL(config.GetTLSConfig())
				err := server.StartTLS()
				Expect(err).To(Succeed())

				// Wait for http server to start
				time.Sleep(time.Second)

				certPool := x509.NewCertPool()
				ca, err := ioutil.ReadFile("../../cert/ca.crt")
				Expect(err).To(Succeed(), "could not read ca file for gpfdist")
				ok := certPool.AppendCertsFromPEM(ca)
				Expect(ok).To(BeTrue(), "could not append ca for gpfdist")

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

			It("Start gpfdist server with TLS 1.3, test client with different TLS version", func() {
				server := NewServer("127.0.0.1:8080")
				config := common.NewSSLConfig(
					"../../cert/server.crt",
					"../../cert/server.key",
					"../../cert/ca.crt",
					"1.3")

				server.SetSSL(config.GetTLSConfig())
				err := server.StartTLS()
				Expect(err).To(Succeed())
				defer func() {
					_ = server.Stop()
				}()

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

				tlsconfig := &tls.Config{
					RootCAs:    certPool,
					ServerName: "gpss_s",
					MaxVersion: tls.VersionTLS12,
				}
				client := http.Client{Transport: &http.Transport{
					DisableKeepAlives: true,
					TLSClientConfig:   tlsconfig,
				}}
				_, err = client.Get("https://127.0.0.1:8080/")
				Expect(err.Error()).To(ContainSubstring("protocol version not supported"))

				tlsconfig.MaxVersion = tls.VersionTLS13
				client = http.Client{Transport: &http.Transport{
					DisableKeepAlives: true,
					TLSClientConfig:   tlsconfig,
				}}
				resp, err := client.Get("https://127.0.0.1:8080/")
				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
			})
		})
	})
})
