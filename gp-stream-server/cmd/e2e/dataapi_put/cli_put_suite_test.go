package cli_put_test

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var (
	totalCtx, endAll = context.WithTimeout(context.Background(), 30*time.Minute)
	gpsscmd          *exec.Cmd
	sconfig          *common.Config
	testdb           db.GPDBConnection
	gpssSrc          string
	ProjectPath      string
)

func TestFileload(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "DataAPI Suite")
}

var _ = BeforeSuite(func() {
	var ok bool
	ProjectPath = "../"
	gpssSrc, ok = os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		Fail("GPSS_SRC_PATH is not set")
	}
	testdb = testutil.OpenTestDbConnection()
	var err error
	sconfig, err = common.GetConfig("")
	if err != nil {
		Fail(err.Error())
	}
	gpsscmd, err = testutil.StartGpssServerWithConfigNoOutput(totalCtx, sconfig)
	Expect(err).To(BeNil())
})

var _ = AfterSuite(func() {
	testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
	testdb.Close()
	endAll()
})

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func generateCsvData(fileName string, pattern []string, numLines int) error {
	file, err := os.Create(fileName)
	if err != nil {
		return err
	}
	defer file.Close()

	w := csv.NewWriter(file)
	for i := 0; i < numLines; i++ {
		if err := w.Write(pattern); err != nil {
			return err
		}
	}

	// Write any buffered data to the underlying writer (standard output).
	w.Flush()

	if err := w.Error(); err != nil {
		return err
	}
	return nil
}
