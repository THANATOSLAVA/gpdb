package ssl_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io/ioutil"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path"
	"testing"
	"time"

	"github.com/onsi/ginkgo"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func TestSsl(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Ssl Suite")
}

const (
	gpssConfigSsl = "/tmp/gpss_ssl.json"
)

var (
	cleanGpss context.CancelFunc
	testdb    db.GPDBConnection
	gpsscmd   *exec.Cmd
)
var _ = BeforeSuite(func() {
	var ctx context.Context
	var flag testutil.Flager = testutil.EmptyFlag()

	mdd, ok := os.LookupEnv("MASTER_DATA_DIRECTORY")
	if !ok {
		ginkgo.Fail("MASTER_DATA_DIRECTORY is not set")
	}

	_ = exec.Command("dropdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	err := exec.Command("createdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	cert := path.Join(mdd, "gpfdists/server.crt")
	key := path.Join(mdd, "gpfdists/server.key")
	ca := path.Join(mdd, "gpfdists/root.crt")

	config := testutil.NewGpssConfig(true)
	config.ListenAddress.Host, _ = os.Hostname()
	config.Gpfdist.Certificate = common.NewSSLConfig(cert, key, ca, "1.2")

	cert = "/tmp/ssl_test.crt"
	key = "/tmp/ssl_test.key"
	ca = cert
	err = generateKeyPair(cert, key)
	if err != nil {
		Fail(fmt.Sprintf("Fail to generate key pair: %v", err))
	}
	config.ListenAddress.Certificate = common.NewSSLConfig(cert, key, ca, "1.2")
	testutil.WriteGpssConfigFile(config, gpssConfigSsl)
	flag = testutil.WithArgument(flag, gpssConfigSsl)
	flag = testutil.WithGpssArgsPrefix(flag)

	ctx, cleanGpss = context.WithCancel(context.Background())
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(ctx, flag)
	if err != nil {
		ginkgo.Fail(err.Error())
	}
	err = testutil.WaitForAddress(ctx, config.GpfdistAddress())
	if err != nil {
		ginkgo.Fail(err.Error())
	}
	testdb = testutil.OpenTestDbConnection()

	// Test gpfdists port is enabled for SSL
	conn, err := tls.Dial("tcp", config.GpfdistAddress(), &tls.Config{
		InsecureSkipVerify: true,
	})
	if err != nil {
		ginkgo.Fail("SSL connetion test failed: " + err.Error())
	}

	conn.Close()
})

var _ = AfterSuite(func() {
	if cleanGpss != nil {
		testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
		cleanGpss()
	}
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

// generate a self-signed certificate and its private key, using hostname as common name
func generateKeyPair(certfile, keyfile string) error {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	keyUsage := x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign
	notBefore := time.Now()
	notAfter := notBefore.AddDate(1, 0, 0)

	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return err
	}
	name, _ := os.Hostname()
	ip := net.ParseIP("127.0.0.1")
	cert := x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			CommonName: name,
		},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              keyUsage,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{name},
		IPAddresses:           []net.IP{ip},
	}

	data, err := x509.CreateCertificate(rand.Reader, &cert, &cert, &priv.PublicKey, priv)
	if err != nil {
		return err
	}
	pemdata := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: data})
	err = ioutil.WriteFile(certfile, pemdata, 0666)
	if err != nil {
		return err
	}
	privBytes, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return err
	}
	pemdata = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privBytes})
	return ioutil.WriteFile(keyfile, pemdata, 0666)
}
