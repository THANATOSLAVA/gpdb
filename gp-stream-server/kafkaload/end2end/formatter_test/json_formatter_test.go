package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka load JSON formatter test", func() {
	Describe("gpkafka load JSON format to table directly", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_json;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("load json data without newline", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := `{"a": 1, "b": 2}`
			configFile := GetConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(1))
		})

		It("load json data fail after dropping extensions", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), `DROP EXTENSION IF EXISTS gpss;`)
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := `{"a": 1, "b": 2}`
			configFile := GetConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			//remove \" for gpdb6
			output = strings.Replace(output, "\"", "", -1)
			gplog.Debug("kafka load output: %v", output)
			Expect(strings.Contains(output, "formatter function json_in of type readable was not found")).To(BeTrue())

			//create extension after testing
			testhelper.AssertQueryRuns(TestdbConn.Connection(), `CREATE EXTENSION IF NOT EXISTS gpss;`)
		})

		It("load json data with newline", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := GetConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(1))
		})

		It("load multiple json data with newline", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")
			lines := 3
			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := GetConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)
			}
			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			TestdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(lines))
		})
	})

	Describe("gpkafka load JSON format to table with expression", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_2_column_from_json;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("load json data without newline", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c1 int, c2 text);")

			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := GetConfigPath("end2end_test_json_expression.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			type ResultType struct {
				C1 *int
				C2 *string
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Connection().Select(&result, "SELECT c1,c2 FROM tbl_2_column_from_json;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(1))
			Expect(*result[0].C2).To(Equal("abc"))
		})
	})
})
