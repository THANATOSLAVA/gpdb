package load

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpss load reuse external table", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		DropHistoryTables(TestdbConn.Connection())

	})
	It("Reuse external and report error", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		Loader.KafkaLoaderEndEOF(configFile)

		//Submit another job which will reuse the external table and export error
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		gplog.Debug(output)
		Expect(strings.Contains(output, "Check insert into target table clause failed")).To(BeTrue())
	})

	It("Not reuse external", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		Loader.KafkaLoaderEndEOF(configFile)

		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := Loader.KafkaLoaderEndEOF(configFile, NoReuse())

		gplog.Debug(output)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0]).To(Equal(1))
		//reset the external table
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 text);")
		_, err = Loader.KafkaLoaderEndEOF(configFile, NoReuse())
		Expect(err).To(BeNil())
	})
})
