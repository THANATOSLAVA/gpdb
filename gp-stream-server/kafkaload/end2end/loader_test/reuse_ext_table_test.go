package load

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpss load reuse external table", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
		DropHistoryTables(TestdbConn)

	})
	It("Reuse external and report error", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		Loader.KafkaLoaderEndEOF(configFile)

		//Submit another job which will reuse the external table and export error
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).NotTo(BeNil())
		gplog.Debug(output)
		errmsg := `pq: column "c2" is of type integer but expression is of type text: Check executor failed`
		Expect(strings.Contains(output, errmsg)).To(BeTrue())
	})

	It("Not reuse external", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := GetConfigPath("simple_correct.yml")
		config := kafkaconfig.ParseConfig(configFile)

		KafkaWriteMessages([]string{"test"}, config)
		Loader.KafkaLoaderEndEOF(configFile)

		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c2 int);")
		KafkaWriteMessages([]string{"1"}, config)
		output, err := Loader.KafkaLoaderEndEOF(configFile, NoReuse())

		gplog.Debug(output)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text;"))
		Expect(result[0]).To(Equal(1))
		//reset the external table
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 text);")
		_, err = Loader.KafkaLoaderEndEOF(configFile, NoReuse())
		Expect(err).To(BeNil())
	})
})
