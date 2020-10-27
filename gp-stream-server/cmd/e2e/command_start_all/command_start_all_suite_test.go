package command_start_all

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	suiteContext, suiteCancelFunc = context.WithTimeout(context.Background(), 30*time.Minute)
	gpssCommand                   *exec.Cmd
	output                        <-chan string
	testDB                        db.GPDBConnection
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Commands Suite")
}

var _ = BeforeSuite(func() {
	configFiles := []string{
		"simple_correct_test_start_all_1.yml",
		"simple_correct_test_start_all_2.yml"}

	for _, configFilePath := range configFiles {
		configFile := testutil.GetTestDataPath(configFilePath)
		config, err := jobconfig.ParseConfig(configFile)
		Expect(err).NotTo(HaveOccurred())
		testutil.CreateTopic(config.Kafka.Source.Topic, 1, config.Kafka.Source.Brokers)
	}

	testDB = testutil.OpenTestDbConnection()

	var err error
	gpssCommand, output, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
	// Wait for gpss to close stdout pipe
	for range output {
	}
	suiteCancelFunc()
})
var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
