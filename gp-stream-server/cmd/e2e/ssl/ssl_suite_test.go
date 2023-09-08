package ssl_test

import (
	"context"
	"crypto/tls"
	"fmt"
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
	"github.com/pivotal/gp-stream-server/utils/testhelper"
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
	flag := testutil.EmptyFlag()

	cdd, ok := os.LookupEnv("COORDINATOR_DATA_DIRECTORY")
	if !ok {
		ginkgo.Fail("COORDINATOR_DATA_DIRECTORY is not set")
	}
	_ = exec.Command("dropdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	err := exec.Command("createdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	cert := path.Join(cdd, "gpfdists/server.crt")
	key := path.Join(cdd, "gpfdists/server.key")
	ca := path.Join(cdd, "gpfdists/root.crt")

	config := testutil.NewGpssConfig(true)
	config.ListenAddress.Host, _ = os.Hostname()
	config.Gpfdist.Certificate = common.NewSSLConfig(cert, key, ca, "1.2")

	cert = "/tmp/ssl_test.crt"
	key = "/tmp/ssl_test.key"
	ca = cert
	err = testhelper.GenerateKeyPair(cert, key)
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
	testdb.Close()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
