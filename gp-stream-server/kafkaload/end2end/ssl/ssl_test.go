package ssltest

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end"
	"path"
	"strings"
)

func getConfigPath(configFile string) string {
	return path.Join("../../config", configFile)
}

var _ = Describe("kafkloader loads message by ssl", func() {
	Describe("kafka loads with ssl", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
			KafkaloaderPath = "../../../cli/gpkafka"
		})
		AfterEach(func() {
			stopGpss()
		})

		It("load a string from kafka into database by ssl", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := getConfigPath("simple_correct_ssl.yml")
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("encryption is configured true, but there are no certificate kyes in gpss config", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config_without_keys.json")
			configFilessl := getConfigPath("simple_correct_ssl.yml")
			output, _ := KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			Expect(strings.Contains(string(output), "Missing Encryption in gpss config file")).To(BeTrue())
		})
	})
})
