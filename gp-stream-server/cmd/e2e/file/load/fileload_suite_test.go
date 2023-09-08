package fileload_test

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
)

func TestFileload(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Fileload Suite")
}

const gpformatterUDF = `CREATE OR REPLACE FUNCTION formatter_in() RETURNS record
AS '$libdir/gpformatter.so', 'formatter_import'
LANGUAGE C STABLE;`

var _ = BeforeSuite(func() {
	testdb = testutil.OpenTestDbConnection()
	var err error
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
	testutil.AssertQueryRuns(testdb, gpformatterUDF)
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
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})
