package ssltest

import (
	"fmt"
	"os/exec"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader loads message by sasl", func() {
	Describe("kafka loads with sasl ssl", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			_ = exec.Command("kdestroy").Run()
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
		})
		AfterEach(func() {
			stopGpss()
		})

		It("load a string from kafka into database by sasl ssl", func() {
			message := "test string1"

			configFilessl := GetConfigPath("simple_correct_sasl_ssl.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gpss.Glogger.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
		It("load a string from kafka into database by sasl ssl fail, server port is invalid for kerberos", func() {
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_port.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
		It("load a string from kafka into database by sasl ssl fail, invalid service", func() {
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_service.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
		It("load a string from kafka into database by sasl ssl fail, invalid protocol", func() {
			message := "test string1"

			configFilessl := GetConfigPath("end2end_test_kerberos_invalid_protocol.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFilessl)
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
	})
	Describe("kafka loads with sasl plaintext", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
			err := exec.Command("kdestroy").Run()
			Expect(err).Should(Succeed())
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			startGpss("config.json")
		})
		AfterEach(func() {
			stopGpss()
		})

		It("load a string from kafka into database by sasl plaintext", func() {
			message := "test string1"

			configFileKrb := GetConfigPath("simple_correct_sasl_plaintext.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFileKrb)
			gpss.Glogger.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
		It("load a string from kafka into database by sasl plaintext fail, invalid protocol", func() {
			message := "test string1"

			configFileKrb := GetConfigPath("end2end_test_kerberos_plaintext_invalid_protocol.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFileKrb)
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
		It("load a string from kafka into database by sasl plaintext fail, invalid kinit", func() {
			message := "test string1"

			configFileKrb := GetConfigPath("end2end_test_kerberos_invalid_kinit.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFileKrb)
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
		//when sasl.kerberos.kinit.cmd is empty, it will be set to `true` in gpss instead of default kinit cmd
		//"",'',or nothing are empty string in yml file.
		It("sasl plaintext,sasl.kerberos.kinit.cmd is empty, no key to use", func() {
			message := "test string1"

			configFileKrb := GetConfigPath("end2end_test_kerberos_empty_kinitcmd.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, err := Loader.KafkaLoaderEndEOF(configFileKrb)
			Expect(err).NotTo(BeNil())
			gpss.Glogger.Debug(output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
		})
		It("sasl plaintext,sasl.kerberos.kinit.cmd is empty and use cached key", func() {
			message := "test string1"

			configFileKrb := GetConfigPath("simple_correct_sasl_plaintext.yml")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, err := Loader.KafkaLoaderEndEOF(configFileKrb)
			Expect(err).To(BeNil())
			gpss.Glogger.Debug(output)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))

			configFileKrb = GetConfigPath("end2end_test_kerberos_empty_kinitcmd.yml")
			KafkaWriteMessages([]string{message}, config)
			output, err = Loader.KafkaLoaderEndEOF(configFileKrb)
			Expect(err).To(BeNil())
			gpss.Glogger.Debug(output)
			result = make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(2))
		})
	})
})
