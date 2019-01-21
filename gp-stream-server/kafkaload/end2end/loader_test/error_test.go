package load

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("kafkloader end to end error test", func() {
	Describe("kafka loader end_to_end exports kafka connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("gpkafkaload should run successfully if there is an invalid broker and a correct broker", func() {
			message := "test string2"
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			//TODO:figure out why write to kafka failed with end2end_test_contains_invalid_brokers.yml
			configFile := GetConfigPath("end2end_test_contains_invalid_brokers.yml")
			correctConfigFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(correctConfigFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})
		It(`librdkafka should get "connection refused" if the only broker is invalid`, func() {
			message := "test string2"
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			correctConfigFile := GetConfigPath("simple_correct.yml")
			config := ParseConfig(correctConfigFile)
			KafkaWriteMessages([]string{message}, config)

			configFile := GetConfigPath("end2end_test_kafka_connection_refused.yml")
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, "Failed to get kafka meta data")).To(BeTrue())
			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(0))
		})

		It("Kafka topic does not exist", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("end2end_test_not_exist_topic.yml")
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, "Topic not_exist_topic does not exist")).To(BeTrue())
		})
	})

	Describe("kafka loader end_to_end exports gpdb connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("failed to connect to gpdb, invalid port", func() {
			message := "test string3"
			configFile := GetConfigPath("end2end_test_gpdb_connection_refused.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, "Connection refused")).To(BeTrue())
			Expect(strings.Contains(output, `Is the server running on host "localhost" and accepting`)).To(BeTrue())
			Expect(strings.Contains(output, `TCP/IP connections on port 5555?`)).To(BeTrue())
		})

		It("non exist db", func() {
			message := "test string4"
			configFile := GetConfigPath("end2end_test_invalid_db.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, `Database "invalid_db" does not exist, exiting`)).To(BeTrue())
		})

		It("non exist schema", func() {
			message := "test string5"
			configFile := GetConfigPath("end2end_test_invalid_schema.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, `schema "non_exist_schema" does not exist`)).To(BeTrue())
		})

		It("non exist table", func() {
			message := "test string6"
			configFile := GetConfigPath("end2end_test_invalid_table.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, `relation "public.non_exist_table" does not exist`)).To(BeTrue())
		})
		It("non exist user name", func() {
			message := "test string7"
			configFile := GetConfigPath("end2end_test_invalid_username.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, `no pg_hba.conf entry for host "127.0.0.1", user "invalid"`)).To(BeTrue())
		})
	})
	Describe("kafka loader end_to_end data format error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_int_int;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("kafka message with newline will be split into multiple rows", func() {
			message := "1, 100\n"

			errorMesage := "missing data for column"
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			//success insert two records
			message = "1, 100\n1,100"
			KafkaWriteMessages([]string{message}, config)
			Loader.KafkaLoaderEndEOF(configFile)

			result := make([]int, 0)
			err := TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(2))
		})

		It("gpkafkaload should error out if column number in data doesn't match target table", func() {
			message := "1, 2, 3"
			errorMesage := "extra data after last expected column"
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		})

		It("gpkafkaload should error out if there's invalid data and the error limit is 0", func() {
			message := "1, 'AAA'"
			errorMesage := "invalid input syntax for integer"
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfig(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit", func() {
			numValidLines := 10
			numInvalidLines := 2
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
			//TODO: Report job result to cli
			//Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", numValidLines))).To(BeTrue())
			//Expect(strings.Contains(output, fmt.Sprintf("Rejected %v rows", numInvalidLines))).To(BeTrue())
		})
		It("gpkafkaload should error out when the number of invalid data reaches error_limit", func() {
			numValidLines := 10
			numInvalidLines := 3
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			result, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(strings.ToLower(result), "segment reject limit reached")).To(BeTrue())
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 33/(300+33) < 10%
			numValidLines := 300
			numInvalidString := 33
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidString; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_int_int where c1=1;"))
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
		})
		It("gpkafkaload should error out when the number of invalid data reaches error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 34/(300+34) > 10%
			numValidLines := 300
			numInvalidString := 34

			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := ParseConfig(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidString; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(strings.ToLower(output), "segment reject limit reached")).To(BeTrue())
		})
	})

})
