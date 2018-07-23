package end2end

import (
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload"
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
			config := kafkaload.ParseConfig(configFile)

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
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, 1)
			writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			gplog.Debug("kafka load output: %v", output)
			gplog.Debug("kafka load error: %v", err)
			Expect(strings.Contains(output, "Column c1 doesn't exist")).To(BeTrue())
		})

		It("columns in different order of target table", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c3 int, c2 TEXT, c1 text);")

			message := "aaa,bbb,123"
			configFile := getConfigPath("end2end_test_columns_with_no_mapping.yml")
			config := kafkaload.ParseConfig(configFile)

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
})
