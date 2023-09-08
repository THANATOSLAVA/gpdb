package s3_test

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strings"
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
	src_config       = "../testdata/gpcloud.conf"
	dst_config       = "/tmp/gpcloud.conf"
)

func TestS3load(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "S3 Suite")
}

var _ = BeforeSuite(func() {
	testdb = testutil.OpenTestDbConnection()
	Expect(testdb).NotTo(BeNil())
	var err error
	gpsscmd, err = testutil.StartDefaultGpssServerNoOutput(totalCtx, testutil.EmptyFlag())
	Expect(err).NotTo(HaveOccurred())
	// save s3 accessid and secret from CI vault
	// get them from environment variable
	// replace s3param_accessid and  s3param_secret in yml
	s3id := os.Getenv("S3-ACCESS-ID")
	s3key := os.Getenv("S3-ACCESS-KEY")
	configFileBytes, err := ioutil.ReadFile(src_config)
	Expect(err).NotTo(HaveOccurred())
	configFile := string(configFileBytes)
	configFile = strings.Replace(configFile, "s3param_accessid", s3id, 1)
	configFile = strings.Replace(configFile, "s3param_secret", s3key, 1)
	err = ioutil.WriteFile(dst_config, []byte(configFile), 0666)
	Expect(err).NotTo(HaveOccurred())
	err = createS3Protocol(testdb)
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
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

func createS3Protocol(conn db.GPDBConnection) (err error) {
	sqlFuncDef := fmt.Sprintf(
		"CREATE OR REPLACE FUNCTION read_from_s3() RETURNS integer AS\n" +
			"        '$libdir/gpcloud.so', 's3_import' LANGUAGE C STABLE;\n" +
			"CREATE OR REPLACE FUNCTION write_to_s3() RETURNS integer AS\n" +
			"        '$libdir/gpcloud.so', 's3_export' LANGUAGE C STABLE;")
	if _, err = conn.Exec(sqlFuncDef); nil != err {
		return
	}
	sqlDefPro := fmt.Sprintf("CREATE PROTOCOL s3 (\n" +
		"        readfunc = read_from_s3,\n" +
		"        writefunc = write_to_s3\n);")
	_, _ = conn.Exec(sqlDefPro) // omit error if s3 already exists
	return
}
