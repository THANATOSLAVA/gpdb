package load

import (
	"flag"
	"fmt"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestEndToEnd(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Load Suite")
}

func init() {
	flag.StringVar(&LoaderType, "type", "", "type is used to control loader type")
}

var _ = BeforeSuite(func() {
	ProjectPath = "../../../"
	SetUpWithGpss("kafka_cov_e2e_loader")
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
