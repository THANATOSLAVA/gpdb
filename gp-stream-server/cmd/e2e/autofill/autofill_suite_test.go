package autofill_test

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	loader           testutil.JobLoader
	gpsscmd          *exec.Cmd
	testdb           db.GPDBConnection
	brokerPort       = 9092
	brokers          = fmt.Sprintf("127.0.0.1:%d", brokerPort)
	connectionCount  = 0
)

func TestLoad(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Load Suite")
}

var _ = BeforeSuite(func() {
	testutil.CreateTopic("test", 1, brokers)
	testdb = testutil.OpenTestDbConnection()
	var err error
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	testdb.Close()
	endAll()
})

var _ = BeforeEach(func() {
	var err error
	loader, err = testutil.GetLoader()
	Expect(err).NotTo(HaveOccurred())

	// count connections before we run each test
	connectionCount, err = testutil.CountConnections(gpsscmd.Process.Pid, brokerPort)
	Expect(err).NotTo(HaveOccurred())

	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)

	// count connections after we run each test
	connectionCountAfterTest, err := testutil.CountConnections(gpsscmd.Process.Pid, brokerPort)
	Expect(err).NotTo(HaveOccurred())
	if connectionCount != connectionCountAfterTest {
		fmt.Println("connection leak detected ")
	}
	Expect(connectionCount).To(Equal(connectionCountAfterTest))
})
