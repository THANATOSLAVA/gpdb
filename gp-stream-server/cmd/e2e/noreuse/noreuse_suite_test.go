package noreuse_test

import (
	"context"
	"fmt"
	"os/exec"
	"testing"
	"time"

	"github.com/onsi/ginkgo"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func TestNoreuse(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Noreuse Suite")
}

var (
	testdb db.GPDBConnection
)

var _ = BeforeSuite(func() {
	testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
	_ = exec.Command("dropdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	err := exec.Command("createdb", "-h", "127.0.0.1", "-U", "gpadmin", "testdb").Run()
	if err != nil {
		Fail(fmt.Sprintf("Could not create testdb: %v", err))
	}

	testdb = testutil.OpenTestDbConnection()
})

var _ = AfterSuite(func() {
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func startGpss(ctx context.Context, reuse bool) *exec.Cmd {
	gpssConfig := "/tmp/gpss_config.json"
	config := testutil.NewGpssConfig(reuse, "", "", "")
	testutil.WriteGpssConfigFile(config, gpssConfig)
	args := testutil.WithArgument(testutil.EmptyFlag(), gpssConfig)
	flag := testutil.WithGpssArgsPrefix(args)
	gpsscmd, output, err := testutil.StartDefaultGpssServer(ctx, flag)
	if err != nil {
		for o := range output {
			fmt.Println(o)
		}
		ginkgo.Fail(err.Error())
	}
	return gpsscmd
}
