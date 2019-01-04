package load

import (
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("kafka loader end_to_end load data from multiple partitions", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
		TruncateTopic("127.0.0.1:9092", "test", []int32{0, 1, 2})
	})

	It("create a topic of 3 partitions, write data to all 3 partitions, gpkafkaload can read all data", func() {
		numPartitions := 3
		//lines per partition
		numLines := 100
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfig(configFile)

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines * numPartitions))
		//FIXME: remove expecting result from output
		//		offsets := getStartOffsetFromLog(output)
		//		Expect(strings.Contains(output, fmt.Sprintf("Inserted %v rows", numLines*numPartitions))).To(BeTrue())
		//		for i := 0; i < numPartitions; i++ {
		//			Expect(strings.Contains(output, fmt.Sprintf("Partition %v at offset %v", i, offsets[i]+numLines-1))).To(BeTrue())
		//		}
	})

	It("create a topic of 3 partitions, write data to 2 out of the 3 partitions, gpkafkaload can read all data", func() {
		writePartitions := 2
		//lines per partition
		numLines := 900
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfig(configFile)

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		for i := 0; i < writePartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
		Expect(result[0]).To(Equal(numLines * writePartitions))
	})
})
