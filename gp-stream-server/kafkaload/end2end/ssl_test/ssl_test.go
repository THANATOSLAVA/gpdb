package ssltest

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader loads message by ssl", func() {
	Describe("kafka loads with ssl", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})
		AfterEach(func() {
			stopGpss()
		})

		It("load a string from kafka into database by ssl", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := GetConfigPath("simple_correct_ssl.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
	})
})
