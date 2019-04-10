package load

import (
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka load user defined function test", func() {
	Describe("gpkafka load JSON format as multiple columns of table by user defined function", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP FUNCTION IF EXISTS parse_json_tbl(json);")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_2_column_from_json;")
			DropHistoryTables(TestdbConn.Connection())
		})

		It("load json data into multiple columns successfully", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c1 int, c2 text);")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), `
			CREATE OR REPLACE FUNCTION parse_json_tbl(value json)
				returns table (x int, y text)
				language plpgsql as $$
			BEGIN
				return query
				select ((value->>'a')::int), ((value->>'b')::text);
			END $$;`)

			lines := 3
			configFile := GetConfigPath("end2end_test_user_defined_function_json.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				message := "{\n"
				message += fmt.Sprintf("	\"a\": %d,\n", i)
				message += "	\"b\": \"abc\"\n"
				message += "}\n"
				WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
					config.Kafka.Input.Source.Topic, 0, 0)
			}

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			type ResultType struct {
				C1 *int
				C2 *string
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Connection().Select(&result, "SELECT c1,c2 FROM tbl_2_column_from_json ORDER BY c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(lines))
			for i := 0; i < lines; i++ {
				Expect(*result[i].C1).To(Equal(i))
				Expect(*result[i].C2).To(Equal("abc"))
			}
		})
		It("load json data into multiple columns and return more rows than input", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c1 int, c2 text);")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), `
			CREATE OR REPLACE FUNCTION parse_json_tbl(value json)
				returns table (x int, y text)
				language plpgsql as $$
			BEGIN
				return query
				select ((value->>'a')::int), ((value->>'b')::text);
				return query
				select ((value->>'a')::int) + 3, ((value->>'b')::text);
			END $$;`)

			lines := 3 //Note: it must be same as the second return of UDF above.
			configFile := GetConfigPath("end2end_test_user_defined_function_json.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				message := "{\n"
				message += fmt.Sprintf("	\"a\": %d,\n", i)
				message += "	\"b\": \"abc\"\n"
				message += "}\n"
				WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
					config.Kafka.Input.Source.Topic, 0, 0)
			}

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			type ResultType struct {
				C1 *int
				C2 *string
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Connection().Select(&result, "SELECT c1,c2 FROM tbl_2_column_from_json ORDER BY c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(lines * 2))
			for i := 0; i < lines*2; i++ {
				Expect(*result[i].C1).To(Equal(i))
				Expect(*result[i].C2).To(Equal("abc"))
			}
		})
		It("load json data into multiple columns with multiple expressions", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c0 int, c1 int, c2 text);")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), `
			CREATE OR REPLACE FUNCTION parse_json_tbl(value json)
				returns table (x int, y text)
				language plpgsql as $$
			BEGIN
				return query
				select ((value->>'a')::int), ((value->>'b')::text);
			END $$;`)

			lines := 3
			configFile := GetConfigPath("end2end_test_user_defined_function_json_multi_exp.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				message := "{\n"
				message += fmt.Sprintf("	\"a\": %d,\n", i)
				message += "	\"b\": \"abc\"\n"
				message += "}\n"
				WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
					config.Kafka.Input.Source.Topic, 0, 0)
			}

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(err).To(BeNil())

			type ResultType struct {
				C0 *int
				C1 *int
				C2 *string
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Connection().Select(&result, "SELECT c0,c1,c2 FROM tbl_2_column_from_json ORDER BY c1;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(lines))
			for i := 0; i < lines; i++ {
				Expect(*result[i].C0).To(Equal(i + 1))
				Expect(*result[i].C1).To(Equal(i))
				Expect(*result[i].C2).To(Equal("abc"))
			}
		})
		It("load json data into multiple columns but the function is not exist", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_2_column_from_json(c2 text, c1 int);")

			lines := 3
			configFile := GetConfigPath("end2end_test_user_defined_function_json.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			for i := 0; i < lines; i++ {
				message := "{\n"
				message += fmt.Sprintf("	\"a\": %d,\n", i)
				message += "	\"b\": \"abc\"\n"
				message += "}\n"
				WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
					config.Kafka.Input.Source.Topic, 0, 0)
			}

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(strings.Contains(output, "function parse_json_tbl(json) does not exist")).To(BeTrue())
		})
	})
})
