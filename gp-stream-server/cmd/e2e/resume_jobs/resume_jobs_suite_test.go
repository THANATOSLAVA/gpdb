package resume_test

import (
	"context"
	"os/exec"
	"syscall"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	testdb db.GPDBConnection
)

func TestResumeJobs(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Job Resume Test Suite")
}

var _ = BeforeSuite(func() {
	testdb = testutil.OpenTestDbConnection()
	Expect(testdb).ToNot(BeNil())
})

var _ = AfterSuite(func() {
	_ = testdb.Close()
})

func startGpss(ctx context.Context, jobStoreConf *common.JobStoreConfig, clearJobStore bool) *exec.Cmd {
	gpssConfig := "/tmp/gpss_config.json"
	config := testutil.NewGpssConfig(false)
	config.JobStore = jobStoreConf
	testutil.WriteGpssConfigFile(config, gpssConfig)
	args := testutil.WithArgument(testutil.EmptyFlag(), gpssConfig)
	if clearJobStore {
		args = testutil.WithClearJobStore(args)
	}
	flag := testutil.WithGpssArgsPrefix(args)
	cmd, _, err := testutil.StartDefaultGpssServer(ctx, flag)
	Expect(err).To(BeNil())
	return cmd
}

func shutdownGpss(gpssCmd *exec.Cmd) {
	// gpss.test is using syscall.SIGTERM to do gracefully shutdown
	_ = gpssCmd.Process.Signal(syscall.SIGTERM)
	_, _ = gpssCmd.Process.Wait()
}
