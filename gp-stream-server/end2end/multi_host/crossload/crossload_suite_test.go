package crossload

import (
	"fmt"
	"os/exec"
	"testing"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = BeforeSuite(func() {
	ProjectPath = "../../../"
	GpssHost = "etl"
	GpdbHost = "gpdb"
	KafkaHost = "kafka"
	GpssProgram = "gpss"
	version := "1.2.6"
	SetUp()
	InstallGpssFormatter(version)
	StartGpssWithVersion(version)
})

var _ = AfterSuite(func() {
	Clean()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func StartGpssWithVersion(version string) {
	err := exec.Command("ssh", GpssHost, "/tmp/build/start_gpss.sh", version).Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	WaitForGpssStarted()
}

func InstallGpssFormatter(version string) {
	output, err := exec.Command("ssh", GpdbHost, "/tmp/build/install_formatter.sh", version).Output()
	if err != nil {
		Fail(fmt.Sprintf("Could not install gpss %v formatter: %v", version, err))
	}
	gplog.Info("InstallGpssFormatter output is: %s", string(output))
}
