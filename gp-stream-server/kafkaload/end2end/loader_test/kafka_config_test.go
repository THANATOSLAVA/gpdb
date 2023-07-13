package load_test

import (
	"fmt"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"

	. "github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	. "github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("kafka load end to end test for kafka config", func() {
	Describe("kafka config fliter", func() {
		var (
			configFileNamePrefix = "end2end_test_kafka_filter_"
			configFileNameV1     = configFileNamePrefix + "V1.yml"
			configFileNameV2     = configFileNamePrefix + "V2.yml"
			content              string
			config               *ForeignSourceJobConfig
		)
		BeforeEach(func() {
			AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_int;")
			DropHistoryTables(TestdbConn)
		})
		table.DescribeTable("kafka config filter", func(id string, count int, configFileName string) {
			AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_int(id INT);")
			content = GetConfigPath(configFileName)
			config = ParseConfigForTest(content)
			KafkaWriteMessages([]string{id}, config)
			output, err := Loader.KafkaLoaderEndEOF(content)
			Expect(err).To(Succeed(), output)
			result := make([]int, 0)
			err = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_int where id = %s;", id))
			Expect(err).To(BeNil())
			Expect(result[0]).To(Equal(count))
		},
			table.Entry("within filter config V1", "15", 1, configFileNameV1),
			table.Entry("within filter config V2", "6", 1, configFileNameV2),
			table.Entry("outside filter config V1", "101", 0, configFileNameV1),
			table.Entry("outside filter config V2", "5", 0, configFileNameV2),
			table.Entry("outside filter config V1", "0", 0, configFileNameV1),
		)
	})
})
