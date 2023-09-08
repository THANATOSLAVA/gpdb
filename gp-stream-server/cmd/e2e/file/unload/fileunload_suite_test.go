package fileload_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/pivotal/gp-stream-server/utils/testhelper"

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

func TestFileUnload(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "FileUnload Suite")
}

var _ = BeforeSuite(func() {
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
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)

	testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_file_unload;")
	testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_file_unload(id BIGINT, name TEXT, age int);")
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func prepareRows(count int) error {
	for i := 1; i <= count; i++ {
		sql := fmt.Sprintf("insert into tbl_file_unload values(%d,'n%d',%d)", i, i, i+10)
		_, err := testdb.Exec(sql)
		if err != nil {
			return err
		}
	}
	return nil
}

func prepareRandomRows(count int) error {
	sql := fmt.Sprintf("insert into tbl_file_unload SELECT generate_series(1,%d) AS id, md5(random()::text) AS name,generate_series(1,%d) AS age", count, count)
	_, err := testdb.Exec(sql)
	return err
}

func countFileLines(file string) (int, error) {
	r, err := os.Open(file)
	if err != nil {
		return 0, err
	}
	defer r.Close()
	buf := make([]byte, 32*1024)
	count := 0
	lineSep := []byte{'\n'}
	for {
		c, err := r.Read(buf)
		count += bytes.Count(buf[:c], lineSep)
		if err == io.EOF {
			return count, nil
		}
		if err != nil {
			return count, err
		}
	}
}
