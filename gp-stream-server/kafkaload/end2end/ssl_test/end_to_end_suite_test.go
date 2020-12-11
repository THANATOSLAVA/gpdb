package ssltest

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gexec"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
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

var (
	cancelGpss context.CancelFunc
)

func startGpss(configFile string) {
	path := os.Getenv("LD_LIBRARY_PATH")
	os.Setenv("LD_LIBRARY_PATH", "/usr/local/lib:"+path)
	var ctx context.Context
	var flag testutil.Flager = testutil.EmptyFlag()

	flag = testutil.WithArgument(flag, configFile)
	flag = testutil.WithGpssArgsPrefix(flag)

	ctx, cancelGpss = context.WithCancel(context.Background())
	_, err := testutil.StartDefaultGpssServerNoOutput(ctx, flag)
	Expect(err).To(BeNil())
}

func stopGpss() {
	cancelGpss()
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
