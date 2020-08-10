package ssltest

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpss grpc SSL connection test", func() {
	Describe("gpss listening grpc port with ssl", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})
		AfterEach(func() {
			stopGpss()
		})

		It("gpsscli loads a string with encrypted grpc connection, don't check CA", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("gpss_grpc_ssl.json")
			message := "test string1"

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile, NoCheckCA())
			gplog.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("gpsscli loads a string with SSL grpc connection", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("gpss_grpc_ssl.json")
			message := "test string1"

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile, CliConfig("gpsscli_grpc_ssl.json"), RemoteGpss("localhost"))
			gplog.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It("gpsscli fails to load data if gpss host is 127.0.0.1  with SSL grpc connection", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("gpss_grpc_ssl.json")
			message := "test string1"

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, err := Loader.KafkaLoaderEndEOF(configFile, CliConfig("gpsscli_grpc_ssl.json"), RemoteGpss("127.0.0.1"))
			gplog.Debug(output)
			Expect(err).NotTo(BeNil())
			Expect(output).To(ContainSubstring("cannot validate certificate for 127.0.0.1 because it doesn't contain any IP SANs"))
		})

		It("gpsscli fails to load data if gpss server is insecure", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, err := Loader.KafkaLoaderEndEOF(configFile, CliConfig("gpsscli_grpc_ssl.json"))
			gplog.Debug(output)
			Expect(err).NotTo(BeNil())
			Expect(output).To(ContainSubstring("first record does not look like a TLS handshake"))
		})
	})
})
