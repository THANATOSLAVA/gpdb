package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("gpkafka load JSON formatter test", func() {
	Describe("gpkafka load JSON format to table directly", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_json;")
			dropHistoryTables(testdbConn.Connection())
		})

		It("load json data without newline", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := `{"a": 1, "b": 2}`
			configFile := getConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(1))
		})

		It("load json data fail after dropping extensions", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), `DROP EXTENSION IF EXISTS gpss;`)
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := `{"a": 1, "b": 2}`
			configFile := getConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "formatter function json_in of type readable was not found")).To(BeTrue())

			//create extension after testing
			testhelper.AssertQueryRuns(testdbConn.Connection(), `CREATE EXTENSION IF NOT EXISTS gpss;`)
		})

		It("load json data with newline", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")

			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := getConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(1))
		})

		It("load multiple json data with newline", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_json(value json);")
			lines := 3
			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := getConfigPath("end2end_test_json_formatter.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				writeToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)
			}
			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT COUNT(*) FROM tbl_1_column_json;")
			Expect(result[0]).To(Equal(lines))
		})
	})

	Describe("gpkafka load JSON format to table with expression", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_2_column_from_json;")
			dropHistoryTables(testdbConn.Connection())
		})

		It("load json data without newline", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c1 int, c2 text);")

			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := getConfigPath("end2end_test_json_expression.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			type ResultType struct {
				C1 *int
				C2 *string
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2 FROM tbl_2_column_from_json;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(1))
			Expect(*result[0].C2).To(Equal("abc"))
		})
	})
})
