package end2end

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpkafka load column mapping", func() {
	Describe("columns exist, no mapping", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})

		It("columns contains ignored", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT, c2 TEXT, c3 int);")

			message := "aaa,bbb,123"
			configFile := getConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)

			type ResultType struct {
				C1 *string
				C2 *string
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_1_column_text;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal("aaa"))
			Expect(result[0].C2).To(BeNil())
			Expect(*result[0].C3).To(Equal(123))
		})

		It("columns doesn't exist in target table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(a1 TEXT, a2 TEXT, a3 int);")

			message := "aaa,bbb,123"
			configFile := getConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(strings.Contains(output, "Check insert into target table clause failed")).To(BeTrue())
		})

		It("columns in different order of target table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c3 int, c2 TEXT, c1 text);")

			message := "aaa,bbb,123"
			configFile := getConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)

			type ResultType struct {
				C1 *string
				C2 *string
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_1_column_text;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal("aaa"))
			Expect(result[0].C2).To(BeNil())
			Expect(*result[0].C3).To(Equal(123))
		})
	})

	Describe("columns mapping test", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_3_column_int;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_3_column_int_75ac2db47d161189ff5b05ccd342056e;")
		})

		It("input column is empty, mapping columns are configured", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2,c3) = (123, 456, 789)
			configFile := getConfigPath("end2end_test_columns_with_mapping_only.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(456 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input column is empty, mapping column doesn't exist in target table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(a1 int, a2 int, a3 int);")

			message := "123,456,789"
			configFile := getConfigPath("end2end_test_columns_with_mapping_only.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, "Check insert into target table clause failed")).To(BeTrue())
		})

		It("input column is empty, mapping columns are configured in different order", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2,c3) = (123, 456, 789)
			configFile := getConfigPath("end2end_test_columns_with_mapping_disorder.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(456 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input columns have ignored, and mapping columns are configured", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, ingore_2, c3) = (123, 456, 789)
			configFile := getConfigPath("end2end_test_columns_with_ignored_and_mapping.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(123 * 2))
			Expect(*result[0].C2).To(Equal(789 - 123))
			Expect(*result[0].C3).To(Equal(789 + 1))
		})

		It("input columns in different order, and mapping columns are configured", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c3 int, c2 int, c1 int);")

			message := "123,456,789"
			//external table (c3, c2, c1) = (123, 456, 789)
			configFile := getConfigPath("end2end_test_columns_with_input_disorder_and_mapping.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())

			Expect(len(result)).To(Equal(1))
			Expect(*result[0].C1).To(Equal(789 * 2))
			Expect(*result[0].C2).To(Equal(456 - 789))
			Expect(*result[0].C3).To(Equal(123 + 1))
		})

		It("input columns in same then different order, it will create two different external table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123,456,789"
			//external table (c1, c2, c3) = (123, 456, 789)
			configFile := getConfigPath("end2end_test_columns_with_same_order.yml")
			config := ParseConfig(configFile)
			extSchema := config.Kafka.Metadata.Schema
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE SCHEMA "+extSchema)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			//external table (c3, c2, c1) = (123, 456, 789)
			configFile = getConfigPath("end2end_test_columns_with_different_order.yml")
			config = ParseConfig(configFile)

			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err = kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			//check external table exist in staging schema
			cmd := exec.Command("psql", "-h", "localhost", "-U", "gpadmin", "testdb", "-c", fmt.Sprintf("\\dE %s.gpkafkaloadext*", extSchema))
			extTables, err := cmd.CombinedOutput()
			Expect(err).Should(BeNil())
			gplog.Debug("ext tables: %s", string(extTables))
			Expect(strings.Contains(string(extTables), "2 rows")).To(BeTrue())
		})
		It("input columns are subset of target table columns", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_3_column_int(c1 int, c2 int, c3 int);")

			message := "123"
			configFile := getConfigPath("end2end_test_columns_input_subset_of_target_table.yml")
			config := ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			Expect(err).Should(BeNil())

			type ResultType struct {
				C1 *int
				C2 *int
				C3 *int
			}
			result := make([]ResultType, 0)
			err = testdbConn.Connection().Select(&result, "SELECT c1,c2,c3 FROM tbl_3_column_int;")
			Expect(err).To(BeNil())
			Expect(len(result)).To(Equal(1))
			Expect(result[0].C1).To(BeNil())
			Expect(*result[0].C2).To(Equal(123))
			Expect(result[0].C3).To(BeNil())
		})
	})
})
