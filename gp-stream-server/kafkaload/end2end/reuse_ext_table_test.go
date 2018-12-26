package end2end

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"strings"
)

var _ = Describe("gpss load reuse external table", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		DropHistoryTables(testdbConn.Connection())

	})
	It("Reuse external and report error", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		KafkaLoaderEndEOF(configFile)

		//Submit another job which will reuse the external table and export error
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		gplog.Debug(output)
		Expect(strings.Contains(output, "Check insert into target table clause failed")).To(BeTrue())
	})

	It("Not reuse external", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		KafkaLoaderEndEOF(configFile)

		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := kafkaLoaderNoReuseEOF(configFile)
		gplog.Debug(output)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0]).To(Equal(1))
		//reset the external table
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 text);")
		_, err = kafkaLoaderNoReuseEOF(configFile)
		Expect(err).To(BeNil())
	})
})
