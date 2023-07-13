package gpfdist_test

import (
	"crypto/tls"
	"crypto/x509"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"io/ioutil"
	"net/http"
	"os"
	"path"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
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
				server := gpfdist.NewServer("127.0.0.1:8080")
				Expect(server.Start(nil)).To(BeNil())

				// Wait for http server to start
				time.Sleep(time.Second)

				client := http.Client{
					Transport: &http.Transport{
						DisableKeepAlives: true,
					}}
				req, _ := http.NewRequest("GET", "http://127.0.0.1:8080", nil)
				req.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				resp, err := client.Do(req)

				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
				err = server.Stop()
				Expect(err).To(BeNil())
			})

			It("Start two gpfdist server on same port, one will fail", func() {
				server1 := gpfdist.NewServer("127.0.0.1:8080")
				server2 := gpfdist.NewServer("127.0.0.1:8080")
				Expect(server1.Start(nil)).To(BeNil())
				time.Sleep(time.Second)
				Expect(server2.Start(nil)).NotTo(BeNil())
				Expect(server1.Stop()).To(BeNil())
				Expect(server2.Stop()).To(BeNil())
			})
		})

		Context("Server TLS", func() {
			certDir := ""
			certPath := ""
			caPath := ""
			keyPath := ""
			hostName := ""
			BeforeEach(func() {
				var err error
				hostName, err = os.Hostname()
				Expect(err).To(Succeed())
				certDir, err = ioutil.TempDir(os.TempDir(), "gpss_tls_test")
				Expect(err).To(Succeed())
				certPath = path.Join(certDir, "test.crt")
				caPath = certPath
				keyPath = path.Join(certDir, "test.key")
				err = testhelper.GenerateKeyPair(certPath, keyPath)
				Expect(err).To(Succeed())
			})

			AfterEach(func() {
				os.RemoveAll(certDir)
			})

			It("Start gpfdist server, send http request, and shut down. Using correct keys and certs.", func() {
				server := gpfdist.NewServer("127.0.0.1:8080")
				config := common.SSLConfig{
					CertFile: certPath,
					KeyFile:  keyPath,
					CAFile:   certPath,
				}
				err := server.Start(config.GetTLSConfig())
				Expect(err).To(Succeed())

				// Wait for http server to start
				time.Sleep(time.Second)

				certPool := x509.NewCertPool()
				ca, err := ioutil.ReadFile(caPath)
				Expect(err).To(Succeed(), "could not read ca file for gpfdist")
				ok := certPool.AppendCertsFromPEM(ca)
				Expect(ok).To(BeTrue(), "could not append ca for gpfdist")

				transport := &http.Transport{
					DisableKeepAlives: true,
					TLSClientConfig: &tls.Config{
						RootCAs:    certPool,
						ServerName: hostName,
					},
				}
				client := http.Client{Transport: transport}
				req, _ := http.NewRequest("GET", "https://127.0.0.1:8080", nil)
				req.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				resp, err := client.Do(req)

				Expect(err).To(Succeed())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
				err = server.Stop()
				Expect(err).To(Succeed())
			})

			It("Start gpfdist server with TLS 1.3, test client with different TLS version", func() {
				server := gpfdist.NewServer("127.0.0.1:8080")
				config := common.NewSSLConfig(
					certPath,
					keyPath,
					caPath,
					"1.3")

				err := server.Start(config.GetTLSConfig())
				Expect(err).To(Succeed())
				defer func() {
					_ = server.Stop()
				}()

				// Wait for http server to start
				time.Sleep(time.Second)

				certPool := x509.NewCertPool()
				ca, err := ioutil.ReadFile(caPath)
				Expect(err).To(Succeed())
				ok := certPool.AppendCertsFromPEM(ca)
				Expect(ok).To(BeTrue(), "could not append ca for gpfdist")

				tlsconfig := &tls.Config{
					RootCAs:    certPool,
					ServerName: hostName,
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
				req, _ := http.NewRequest("GET", "https://127.0.0.1:8080", nil)
				req.Header.Set(gpfdist.HeaderProtocol, gpfdist.ProtocolV1)
				resp, err := client.Do(req)
				Expect(err).To(BeNil())
				Expect(resp.StatusCode).To(Equal(http.StatusNotFound))
			})
		})
	})
})
