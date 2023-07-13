package noreuse_test

import (
	"context"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/parse"
)

var _ = Describe("gpss load reuse external table", func() {
	BeforeEach(func() {
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text")
		testutil.DropKafkaHistoryTables(testdb)
	})
	It("Reuse external and report error", func() {
		ctx, cancel := context.WithCancel(context.Background())
		gpsscmd := startGpss(ctx, true)
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			cancel()
		}()

		testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := testutil.GetTestDataPath("simple_correct.yml")
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		config := conf.ForeignSourceKafka

		testutil.KafkaWriteMessages([]string{"test"}, config)
		_, o, err := testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil(), string(o))

		//Submit another job which will reuse the external table and export error
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 int);")
		testutil.KafkaWriteMessages([]string{"1"}, config)
		_, output, err := testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).NotTo(BeNil())
		errmsg := `pq: column "c1" is of type integer but expression is of type text`
		Expect(string(output)).To(ContainSubstring(errmsg))
	})

	It("Not reuse external", func() {
		ctx, cancel := context.WithCancel(context.Background())
		gpsscmd := startGpss(ctx, false)
		defer func() {
			testutil.ShutdownGpssAndSaveCoverageProfile(gpsscmd)
			cancel()
		}()

		testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := testutil.GetTestDataPath("simple_correct.yml")
		conf, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		config := conf.ForeignSourceKafka

		testutil.KafkaWriteMessages([]string{"test"}, config)
		_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil())

		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c2 int);")
		testutil.KafkaWriteMessages([]string{"1"}, config)
		_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = testdb.Select(&result, "SELECT count(*) from tbl_1_column_text;")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(1))
		//reset the external table
		testutil.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text")
		testutil.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 text);")
		_, _, err = testutil.GpsscliLoad(context.Background(), configFile)
		Expect(err).To(BeNil())
	})
})
