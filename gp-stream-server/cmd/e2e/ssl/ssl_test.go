package ssl_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"os"
	"strings"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
)

func writeDataToFile(filepath string, messages []string) {
	os.Remove(filepath)
	f, err := os.Create(filepath)
	Expect(err).To(BeNil())
	defer f.Close()
	lines := len(messages) - 1

	for i := 0; i < lines; i++ {
		fmt.Fprintln(f, messages[i])
	}
	// Write last line without newline to avoid null records.
	fmt.Fprint(f, messages[lines])
}

var _ = Describe("libpq ssl conneciton test", func() {
	It("default mode is prefer", func() {
		var ssl []string
		err := testdb.Select(&ssl, "SHOW ssl")
		Expect(err).To(BeNil())
		Expect(len(ssl)).To(Equal(1))
		Expect(ssl[0]).To(Equal("on"))
	})
})

var _ = Describe("kafkloader end to end integration tests", func() {
	Describe("test grpc TLS version", func() {
		It("test grpc TLS version", func() {
			config, err := common.GetConfig(gpssConfigSsl)
			Expect(err).To(BeNil())
			tlscfg := config.ListenAddress.Certificate.GetTLSConfig()
			conn, err := tls.Dial("tcp", config.GrpcAddress(), tlscfg)
			Expect(err).To(BeNil())
			conn.Close()
			// Server runs with min TLS version 1.2.
			// Connect with TLS 1.0, should be rejected.
			tlscfg.MinVersion = 0
			tlscfg.MaxVersion = tls.VersionTLS10
			conn, err = tls.Dial("tcp", config.GrpcAddress(), tlscfg)
			Expect(conn).To(BeNil())
			Expect(err.Error()).To(ContainSubstring("no supported versions satisfy MinVersion and MaxVersion"))
		})
	})
	Describe("file load end_to_end runs successfully", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
			testutil.DropExternalTables(testdb)
		})

		table.DescribeTable("load 1000 lines from file into database", func(configFile string) {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			numLines := 1000
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			path := testutil.GetTestDataPath(configFile)
			config, err := parse.OmniParseFileToJobConfig(path, nil)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			writeDataToFile(filepath, messages)

			var cmdarg testutil.Flager = testutil.EmptyFlag()
			jobid := testutil.NewJobID()
			cmdarg = testutil.WithArgument(cmdarg, path)
			cmdarg = testutil.WithJobName(cmdarg, jobid)
			cmdarg = testutil.WithQeof(cmdarg)
			cmdarg = testutil.WithConfig(cmdarg, gpssConfigSsl)
			cmdarg = testutil.WithShow(cmdarg)
			out, err := testutil.RunCliLoad(context.Background(), cmdarg)
			Expect(err).To(Succeed(), string(out))
			fmt.Fprint(GinkgoWriter, "RUN cli load end")

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(err).To(Succeed())
			Expect(result[0]).To(Equal(numLines))
			Expect(findGpfdistsExternalTable()).To(BeTrue())

		},
			table.Entry("simple correct", "simple_correct_file.yml"),
			table.Entry("simple correct V3", "v3_simple_correct_file.yml"),
		)

	})

	Describe("file load end_to_end runs successfully with authentication enabled", func() {
		BeforeEach(func() {
			testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_2_column_text;")
			testutil.DropExternalTables(testdb)
		})

		table.DescribeTable("load 100 lines from file into database with authentication enabled", func(configFile string) {
			testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_2_column_text(c1 TEXT);")
			numLines := 100
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("message %d", i)
			}
			path := testutil.GetTestDataPath(configFile)
			config, err := parse.OmniParseFileToJobConfig(path, nil)
			Expect(err).To(BeNil())
			filepath := config.ForeignSourceFile.Source.GetFilePath()
			writeDataToFile(filepath, messages)

			// ssl check
			cmdarg := testutil.EmptyFlag()
			jobid := testutil.NewJobID()
			cmdarg = testutil.WithArgument(cmdarg, path)
			cmdarg = testutil.WithJobName(cmdarg, jobid)
			cmdarg = testutil.WithQeof(cmdarg)
			cmdarg = testutil.WithConfig(cmdarg, gpssConfigSsl)
			cmdarg = testutil.WithShow(cmdarg)
			cmdarg = testutil.WithUserName(cmdarg, "testAuth")
			cmdarg = testutil.WithPassword(cmdarg, "authPwd")
			out, err := testutil.RunCliLoad(context.Background(), cmdarg)
			Expect(err).To(Succeed(), string(out))
			fmt.Fprint(GinkgoWriter, "RUN cli load end")

			result := make([]int, 0)
			err = testdb.Select(&result, "SELECT count(*) from tbl_2_column_text;")
			Expect(err).To(Succeed())
			Expect(result[0]).To(Equal(numLines))
			Expect(findGpfdistsExternalTable()).To(BeTrue())

			// no check CA
			cmdarg1 := testutil.EmptyFlag()
			jobid1 := testutil.NewJobID()
			cmdarg1 = testutil.WithArgument(cmdarg1, path)
			cmdarg1 = testutil.WithJobName(cmdarg1, jobid1)
			cmdarg1 = testutil.WithQeof(cmdarg1)
			cmdarg1 = testutil.WithConfig(cmdarg1, gpssConfigSsl)
			cmdarg1 = testutil.WithShow(cmdarg1)
			cmdarg1 = testutil.WithUserName(cmdarg1, "testAuth")
			cmdarg1 = testutil.WithPassword(cmdarg1, "authPwd")
			cmdarg1 = testutil.WithNoCheckCA(cmdarg1)
			out, err = testutil.RunCliLoad(context.Background(), cmdarg1)
			Expect(err).To(Succeed(), string(out))
			fmt.Fprint(GinkgoWriter, "RUN cli load end")

			result1 := make([]int, 0)
			err = testdb.Select(&result1, "SELECT count(*) from tbl_2_column_text;")
			Expect(err).To(Succeed())
			Expect(result1[0]).To(Equal(numLines * 2))
			Expect(findGpfdistsExternalTable()).To(BeTrue())

		},
			table.Entry("simple correct with authentication enabled", "simple_correct_file_auth.yml"),
		)

	})
})

func findGpfdistsExternalTable() (bool, error) {
	tables := make([]string, 0)
	sql := `SELECT unnest(e.urilocation) AS urilocation
	FROM pg_class c, pg_exttable e, pg_namespace n 
	WHERE c.oid = e.reloid 
	AND c.relnamespace = n.oid 
	AND c.relname LIKE 'gpfileloadext_%%'`
	err := testdb.Select(&tables, sql)
	if err != nil {
		return false, err
	}
	for _, l := range tables {
		if strings.HasPrefix(l, "gpfdists://") {
			return true, nil
		}
	}
	return false, nil
}
