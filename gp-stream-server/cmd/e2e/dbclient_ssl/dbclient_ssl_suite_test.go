package dbclient_ssl_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var (
	testdb  db.GPDBConnection
	gpssSrc string
)

func TestSsl(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Database client Ssl Suite")
}

var _ = BeforeSuite(func() {
	var ok bool
	testdb = testutil.OpenTestDbConnection()
	gpssSrc, ok = os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		Fail("GPSS_SRC_PATH is not set")
	}
})

var _ = AfterSuite(func() {
	testdb.Close()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
