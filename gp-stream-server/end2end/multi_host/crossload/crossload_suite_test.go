package crossload

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var (
	previousGpssHost    string
	previousGpdbHost    string
	previousKafkaHost   string
	previousGpssProgram string
	orderedVersions     string
	comparedVersions    []string
	curVersion          string
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "EndToEnd Suite")
}

var _ = BeforeSuite(func() {
	utils.ProjectPath = "../../../"
	previousGpssHost = utils.GpssHost
	previousGpdbHost = utils.GpdbHost
	previousKafkaHost = utils.KafkaHost
	previousGpssProgram = utils.GpssProgram
	utils.GpssHost = "etl"
	utils.GpdbHost = "gpdb"
	utils.KafkaHost = "kafka"
	utils.GpssProgram = "gpss"
	//This is an initial gpss version
	orderedVersions = strings.TrimSpace(os.Getenv("ORDERED_VERSIONS"))
	Expect(orderedVersions).ToNot(BeEmpty())
	versions := strings.Fields(orderedVersions)
	Expect(len(versions)).Should(BeNumerically(">=", 3))
	utils.SetUp()
	comparedVersions = versions[:len(versions)-1]
	Expect(len(comparedVersions)).Should(BeNumerically(">=", 2))
	curVersion = versions[len(versions)-1]

	InstallGpssFormatter(comparedVersions[0])
	StartGpssWithVersion(comparedVersions[0])
})

var _ = AfterSuite(func() {
	utils.Clean()
	utils.GpssHost = previousGpssHost
	utils.GpdbHost = previousGpdbHost
	utils.KafkaHost = previousKafkaHost
	utils.GpssProgram = previousGpssProgram
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func StartGpssWithVersion(version string) {
	err := exec.Command("ssh", utils.GpssHost, "/tmp/build/start_gpss.sh", version).Start()
	if err != nil {
		Fail(fmt.Sprintf("Could not start gpss: %v", err))
	}
	utils.WaitForGpssStarted()
}

func InstallGpssFormatter(version string) {
	output, err := exec.Command("ssh", utils.GpdbHost, "/tmp/build/install_formatter.sh", version).Output()
	if err != nil {
		Fail(fmt.Sprintf("Could not install gpss %v formatter: %v", version, err))
	}
	fmt.Printf("InstallGpssFormatter output is: %s\r\n", string(output))
}
