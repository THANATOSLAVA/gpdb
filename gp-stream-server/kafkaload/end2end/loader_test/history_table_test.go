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

var _ = Describe("kafka loader end_to_end verify history table", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
		TruncateTopic("127.0.0.1:9092", "test3", []int32{0, 1, 2})
	})

	It("create a topic of 3 partitions, write data to all 3 partitions, history table records correct offsets", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1001
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfig(configFile)

		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		var sql string
		result := make([]int, 0)
		beginOffset := make([]int, 0)
		historyTable := "gpkafka_tbl_1_column_text_5efa3771790fda0c0fbd5e4868c3454b"
		for i := 0; i < numPartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&result, sql)
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&beginOffset, sql)
			Expect(result[0] - beginOffset[0]).To(Equal(numLines))
			result = make([]int, 0)
			beginOffset = make([]int, 0)
		}
	})

	It("create a topic of 3 partitions, write data to 2 of the 3 partitions, history table can record correct offsets", func() {
		numPartitions := 3
		writePartitions := 2
		//lines per partition
		numLines := 1001
		testString := "test string"

		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("end2end_test_multi_partitions.yml")
		config := ParseConfig(configFile)

		for i := 0; i < writePartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
			}
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).Should(BeNil())

		var sql string
		result := make([]int, 0)
		beginOffset := make([]int, 0)
		historyTable := "gpkafka_tbl_1_column_text_5efa3771790fda0c0fbd5e4868c3454b"
		for i := 0; i < writePartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&result, sql)
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&beginOffset, sql)
			Expect(result[0] - beginOffset[0]).To(Equal(numLines))
			result = make([]int, 0)
			beginOffset = make([]int, 0)
		}
		for i := writePartitions; i < numPartitions; i++ {
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&result, sql)
			sql = fmt.Sprintf("select min(beginoffset) from %s where partitionid = %d", historyTable, i)
			TestdbConn.Connection().Select(&beginOffset, sql)
			Expect(result[0] - beginOffset[0]).To(Equal(int(0)))
			result = make([]int, 0)
		}
	})
})
