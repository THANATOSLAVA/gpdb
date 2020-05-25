package end2end

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/db"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka load JSON formatter test", func() {
	describeJSONColumnTest := func(jsonColType string) {
		tableName := fmt.Sprintf("tbl_1_column_%s", jsonColType)
		configFile := ""
		BeforeEach(func() {
			if jsonColType == `jsonb` {
				ver, err := db.GetGPDBVersion(TestdbConn)
				Expect(err).To(Succeed())
				if ver.Major < 6 {
					// jsonb was introduced by gpdb6
					Skip(fmt.Sprintf("Skip jsonb tests for GPDB %v", ver))
				}
			}

			testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("DROP TABLE IF EXISTS %s;", tableName))
			DropHistoryTables(TestdbConn)

			configFile = GetConfigPath(fmt.Sprintf("end2end_test_%s_formatter.yml", jsonColType))
			testhelper.AssertQueryRuns(TestdbConn, fmt.Sprintf("CREATE TABLE %s(value %s);",
				tableName, jsonColType))
		})

		It("load json data without newline", func() {
			message := `{"a": 1, "b": 2}`
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, fmt.Sprintf("SELECT COUNT(*) FROM %s;", tableName))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))
		})

		It("load json data with newline", func() {
			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)

			result := make([]int, 0)
			err := TestdbConn.Select(&result, fmt.Sprintf("SELECT COUNT(*) FROM %s;", tableName))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(1))
		})

		It("load multiple json data with newline", func() {
			lines := 3
			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, 0)
			}
			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			result := make([]int, 0)
			err = TestdbConn.Select(&result, fmt.Sprintf("SELECT COUNT(*) FROM %s;", tableName))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(lines))
		})
	}

	Describe("gpkafka load JSON format to table directly json column", func() {
		describeJSONColumnTest("json")
	})

	Describe("gpkafka load JSON format to table directly jsonb column", func() {
		describeJSONColumnTest("jsonb")
	})

	Describe("gpkafka load JSON format to table with expression", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_2_column_from_json;")
			DropHistoryTables(TestdbConn)
		})

		It("load json data without newline", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_2_column_from_json(c1 int, c2 text);")

			message := "{\n"
			message += "	\"a\": 1,\n"
			message += "	\"b\": \"abc\"\n"
			message += "}\n"
			configFile := GetConfigPath("end2end_test_json_expression.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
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
			err = TestdbConn.Select(&result, "SELECT c1,c2 FROM tbl_2_column_from_json;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(1))
			Expect(*result[0].C2).To(Equal("abc"))
		})
	})
})
