package fileload_test

import (
	"flag"
	"fmt"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestFileload(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Fileload Suite")
}

func init() {
	flag.StringVar(&utils.LoaderType, "type", "", "type is used to control loader type")
}

var _ = BeforeSuite(func() {
	utils.ProjectPath = "../../.."
	utils.SetUpWithGpss("kafka_cov_e2e_loader")
})

var _ = AfterSuite(func() {
	utils.Clean()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
