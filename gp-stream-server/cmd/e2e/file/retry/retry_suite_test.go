package retry_test

import (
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
	testdb db.GPDBConnection
)
var _ = BeforeSuite(func() {
	testdb = testutil.OpenTestDbConnection()
})

var _ = AfterSuite(func() {
	testdb.Close()
})
