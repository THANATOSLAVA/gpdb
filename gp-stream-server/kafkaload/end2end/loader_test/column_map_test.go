package load

import (
	"fmt"
	"os/exec"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka load column mapping", func() {
	Describe("columns exist, no mapping", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		It("columns contains ignored", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT, c2 TEXT, c3 int);")

			message := "aaa,bbb,123"
			configFile := GetConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			gpss.Glogger.Debug("kafka load error: %v", err)

			type ResultType struct {
				C1 *string
				C2 *string
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_1_column_text;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal("aaa"))
			Expect(result[0].C2).To(BeNil())
			Expect(*result[0].C3).To(Equal(123))
		})

		It("columns doesn't exist in target table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(a1 TEXT, a2 TEXT, a3 int);")

			message := "aaa,bbb,123"
			configFile := GetConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			gpss.Glogger.Debug("kafka load error: %v", err)
			errmsg1 := `pq: column "c1" of relation "tbl_1_column_text" does not exist`
			errmsg2 := `pq: column "c3" of relation "tbl_1_column_text" does not exist`
			Expect(output).To(Or(ContainSubstring(errmsg1),
				ContainSubstring(errmsg2)))
		})

		It("columns in different order of target table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c3 int, c2 TEXT, c1 text);")

			message := "aaa,bbb,123"
			configFile := GetConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			gpss.Glogger.Debug("kafka load error: %v", err)

			type ResultType struct {
				C1 *string
				C2 *string
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_1_column_text;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal("aaa"))
			Expect(result[0].C2).To(BeNil())
			Expect(*result[0].C3).To(Equal(123))
		})
	})

	Describe("columns mapping test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_3_column_int;")
			DropHistoryTables(TestdbConn)
		})

		It("input column is empty, mapping columns are configured", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2,c3) = (123, 456, 789)
			configFile := GetConfigPath("end2end_test_columns_with_mapping_only.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(456 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input column is empty, mapping column doesn't exist in target table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(a1 int, a2 int, a3 int);")

			message := "123,456,789"
			configFile := GetConfigPath("end2end_test_columns_with_mapping_only.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			// the column order is unknown because of RPC mapping is unordered.
			errmsg := `pq: column .* of relation "tbl_3_column_int" does not exist`
			Expect(output).To(MatchRegexp(errmsg))
		})

		It("input column is empty, mapping columns are configured in different order", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2,c3) = (123, 456, 789)
			configFile := GetConfigPath("end2end_test_columns_with_mapping_disorder.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(456 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input columns have ignored, and mapping columns are configured", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, ingore_2, c3) = (123, 456, 789)
			configFile := GetConfigPath("end2end_test_columns_with_ignored_and_mapping.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(789 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input columns in different order, and mapping columns are configured", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c3 int, c2 int, c1 int);")

			message := "123,456,789"
			//external table (c3, c2, c1) = (123, 456, 789)
			configFile := GetConfigPath("end2end_test_columns_with_input_disorder_and_mapping.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(789 * 2))
			Expect(*result[0].C2).To(Equal(456 - 789))
			Expect(*result[0].C3).To(Equal(123 + 1))
		})

		It("input columns in same then different order, it will create two different external table", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2, c3) = (123, 456, 789)
			configFile := GetConfigPath("end2end_test_columns_with_same_order.yml")
			config := ParseConfigForTest(configFile)
			extSchema := config.Metadata.Schema
			testhelper.AssertQueryRuns(TestdbConn, "CREATE SCHEMA "+extSchema)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			//external table (c3, c2, c1) = (123, 456, 789)
			configFile = GetConfigPath("end2end_test_columns_with_different_order.yml")
			config = ParseConfigForTest(configFile)
			source = &config.Source

			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err = Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			//check external table exist in staging schema
			cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.gpkafkaloadext*", extSchema))
			extTables, err := cmd.CombinedOutput()
			Expect(err).Should(BeNil())
			gpss.Glogger.Debug("ext tables: %s", string(extTables))
			Expect(string(extTables)).To(ContainSubstring("2 rows"))
		})
		It("input columns are subset of target table columns", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123"
			configFile := GetConfigPath("end2end_test_columns_input_subset_of_target_table.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{message}, source.Brokers,
				source.Topic, 0, 0)

			output, err := Loader.KafkaLoaderEndEOF(configFile)
			gpss.Glogger.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = TestdbConn.Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(BeNil())
			Expect(*result[0].C2).To(Equal(123))
			Expect(result[0].C3).To(BeNil())
		})
	})
})
