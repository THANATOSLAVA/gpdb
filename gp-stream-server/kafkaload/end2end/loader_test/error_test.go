package load

import (
	"fmt"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafkloader end to end error test", func() {
	Describe("kafka loader end_to_end exports kafka connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		It("gpkafkaload should run successfully if there is an invalid broker and a correct broker", func() {
			message := "test string2"
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			//TODO:figure out why write to kafka failed with end2end_test_contains_invalid_brokers.yml
			configFile := GetConfigPath("end2end_test_contains_invalid_brokers.yml")
			correctConfigFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(correctConfigFile)
			KafkaWriteMessages([]string{message}, config)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(result[0]).To(Equal(1))
		})

		It(`librdkafka should get "connection refused" if the only broker is invalid`, func() {
			message := "test string2"
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			correctConfigFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(correctConfigFile)
			KafkaWriteMessages([]string{message}, config)

			configFile := GetConfigPath("end2end_test_kafka_connection_refused.yml")
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			fmt.Printf("got output: %v\n", output)
			Expect(output).To(ContainSubstring(kafkaload.ErrFailToGetKafkaMetaData.Error()))
			result := make([]int, 0)
			err := TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
			Expect(err).To(Succeed())
			Expect(result[0]).To(Equal(0))
		})

		It("ForeignSourceKafka topic does not exist", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("end2end_test_not_exist_topic.yml")
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(output).To(ContainSubstring(kafkaload.ErrKafkaTopicNotExists.Error()))
		})
	})

	Describe("kafka loader end_to_end exports gpdb connection error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		It("failed to connect to gpdb, invalid port", func() {
			message := "test string3"
			configFile := GetConfigPath("end2end_test_gpdb_connection_refused.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(output).To(MatchRegexp(".*5555.*connect: connection refused"))
		})

		It("non exist db", func() {
			message := "test string4"
			configFile := GetConfigPath("end2end_test_invalid_db.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(output).To(ContainSubstring(`database "invalid_db" does not exist`))
		})

		It("non exist schema", func() {
			message := "test string5"
			configFile := GetConfigPath("end2end_test_invalid_schema.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(output).To(ContainSubstring(`schema "non_exist_schema" does not exist`))
		})

		It("non exist table", func() {
			message := "test string6"
			configFile := GetConfigPath("end2end_test_invalid_table.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(output).To(ContainSubstring(`relation "public.non_exist_table" does not exist`))
		})
		It("non exist user name", func() {
			message := "test string7"
			configFile := GetConfigPath("end2end_test_invalid_username.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			// Error message will be different if kerberos is enabled.
			Expect(output).To(SatisfyAny(
				ContainSubstring(`no pg_hba.conf entry for host "127.0.0.1", user "invalid"`),
				ContainSubstring(`pq: authentication failed for user "invalid"`)))
		})
	})
	Describe("kafka loader end_to_end data format error", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_int_int;")
			DropHistoryTables(TestdbConn)
		})

		It("kafka message with newline will be split into multiple rows", func() {
			message := "1, 100\n\n"

			errorMesage := "missing data for column"
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			//without newline in the end, insert successfully
			message = "1, 100"
			KafkaWriteMessages([]string{message}, config)
			o, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil(), o)

			//and with only one newline in the end, insert successfully
			message = "1, 100\n"
			KafkaWriteMessages([]string{message}, config)
			o, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil(), o)

			//success insert two records
			message = "1, 100\n1,100"
			KafkaWriteMessages([]string{message}, config)
			o, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil(), o)

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int where c1=1;")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(4))
		})

		It("gpkafkaload should error out if column number in data doesn't match target table", func() {
			message := "1, 2, 3"
			errorMesage := "extra data after last expected column"
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())
		})

		It("gpkafkaload should error out if there's invalid data and the error limit is 0", func() {
			message := "1, 'AAA'"
			errorMesage := "invalid input syntax for .*integer"
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_no_errorlimit.yml")
			config := ParseConfigForTest(configFile)
			KafkaWriteMessages([]string{message}, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			m, err := regexp.MatchString(errorMesage, output)
			Expect(m).To(BeTrue())
			Expect(err).To(Succeed())
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit", func() {
			numValidLines := 10
			numInvalidLines := 2
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := ParseConfigForTest(configFile)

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
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int where c1=1;")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
			//TODO: Report job result to cli
			//Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", numValidLines))).To(BeTrue())
			//Expect(strings.Contains(output, fmt.Sprintf("Rejected %v rows", numInvalidLines))).To(BeTrue())
		})
		It("gpkafkaload should error out when the number of invalid data reaches error_limit", func() {
			numValidLines := 10
			numInvalidLines := 3
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			result, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.ToLower(result)).To(ContainSubstring("segment reject limit reached"))
		})

		It("gpkafkaload should proceed when the number of invalid data is less than error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 33/(300+33) < 10%
			numValidLines := 300
			numInvalidString := 33
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := ParseConfigForTest(configFile)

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
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int where c1=1;")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
		})
		It("gpkafkaload should error out when the number of invalid data reaches error_limit in percentage", func() {
			// default gp_reject_percent_threshold is 300. 34/(300+34) > 10%
			numValidLines := 3000
			numInvalidString := 1000 // make sure error_limit is triggered

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_10_percent.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidString; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.ToLower(output)).To(ContainSubstring("segment reject limit reached"))
		})
		It("gpkafkaload should replace error job when submit a same named one", func() {
			numValidLines := 10
			numInvalidLines := 3
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_int_int(c1 INT, c2 INT);")

			configFile := GetConfigPath("end2end_test_invalid_data_errorlimit_3.yml")
			config := ParseConfigForTest(configFile)

			messages := make([]string, 0)
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}

			KafkaWriteMessages(messages, config)

			jobName := testutil.NewJobID()
			output, err := Loader.KafkaLoaderEndEOF(configFile, Name(jobName))
			Expect(err).ToNot(BeNil())
			Expect(strings.ToLower(output)).To(ContainSubstring("segment reject limit reached"))
			jobStatusMsg, err := KafkaGetStatus(jobName)
			Expect(err).To(BeNil())
			Expect(jobStatusMsg).To(ContainSubstring(fmt.Sprintf("status %v", testutil.JobErrorMsg)))

			result := make([]int, 0)
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int;")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(0))

			messages = messages[:0]
			for i := 0; i < numValidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, %d", i))
			}
			for i := 0; i < numInvalidLines; i++ {
				messages = append(messages, fmt.Sprintf("1, '%d'", i))
			}
			KafkaWriteMessages(messages, config)
			//Commit second job to run with the same name and different config
			configFile1 := GetConfigPath("end2end_test_invalid_data_errorlimit_4.yml")
			_, err = Loader.KafkaLoaderEndEOF(configFile1, Name(jobName))
			Expect(err).To(BeNil())
			result = result[:0]
			err = TestdbConn.Select(&result, "SELECT count(*) from tbl_int_int;")
			Expect(err).Should(BeNil())
			Expect(result[0]).To(Equal(numValidLines))
		})

	})

})
