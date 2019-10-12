package ssltest

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestSSL(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "SSL Suite")
}

var _ = BeforeSuite(func() {
	ProjectPath = "../../.."
	SetUp()
})

var gpssProcess *os.Process

func startGpss(configFile string) {
	path := os.Getenv("LD_LIBRARY_PATH")
	os.Setenv("LD_LIBRARY_PATH", "/usr/local/lib:"+path)
	cmd := exec.Command("../../../gpss.test", "-test.coverprofile", "/tmp/gpkafka_coverage/kafka_cov_e2e_ssl", "--gpss-args", configFile)
	err := cmd.Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	// wait until gpss is fully started
	for {
		conn, err := net.Dial("tcp", "127.0.0.1:5000")
		if err == nil {
			conn.Close()
			break
		}
		time.Sleep(time.Millisecond * 100)
	}
	gpssProcess = cmd.Process
}

func stopGpss() {
	if gpssProcess != nil {
		gpssProcess.Kill()
		gpssProcess.Wait()
	}
}

var _ = AfterSuite(func() {
	Clean()
	gexec.CleanupBuildArtifacts()
})
var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
