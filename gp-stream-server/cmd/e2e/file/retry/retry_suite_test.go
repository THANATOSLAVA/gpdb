package retry_test

import (
	"context"
	"os/exec"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func TestRetry(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Retry Suite")
}

var (
	cleanGpss context.CancelFunc
	testdb    db.GPDBConnection
	gpsscmd   *exec.Cmd
)
var _ = BeforeSuite(func() {
	testdb = testutil.OpenTestDbConnection()
})

var _ = AfterSuite(func() {
	testdb.Close()
})
