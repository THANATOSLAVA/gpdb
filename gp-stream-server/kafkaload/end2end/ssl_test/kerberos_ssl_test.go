package ssltest

import (
	"fmt"
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader loads message by sasl ssl", func() {
	Describe("kafka loads with sasl ssl", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			exec.Command("kdestroy").Run()
		})
		AfterEach(func() {
			stopGpss()
		})

		It("load a string from kafka into database by sasl ssl", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := GetConfigPath("simple_correct_sasl_ssl.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			result := make([]int, 0)
			TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
		It("load a string from kafka into database by sasl ssl fail, server port is invalid for kerberos", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_port.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			Expect(strings.Contains(string(output), "Broker transport failure: Failed to get kafka meta data")).To(BeTrue())
		})
		It("load a string from kafka into database by sasl ssl fail, invalid service", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_service.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			Expect(strings.Contains(string(output), "Broker transport failure: Failed to get kafka meta data")).To(BeTrue())
		})
		It("load a string from kafka into database by sasl ssl fail, invalid protocol", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_protocol.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gplog.Debug(output)
			Expect(strings.Contains(string(output), "Timed out: Failed to get kafka meta data")).To(BeTrue())
		})
	})
})
