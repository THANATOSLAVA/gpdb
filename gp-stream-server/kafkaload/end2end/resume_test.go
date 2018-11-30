package end2end

import (
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("gpkafka load resume", func() {
	Describe("gpkafka load resume end at eof", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
		})

		It("gpkafka load resumes successfully with one partition has no data first time", func() {
			writePartitions := 1
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct_3_parts.yml")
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
			KafkaLoaderEndEOF(configFile)
			writePartitions = 2
			numLinesSecond := 1

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			KafkaLoaderEndEOF(configFile)
			historyTable := "gpkafka_tbl_1_column_text_5efa3771790fda0c0fbd5e4868c3454b"
			//partition 0 offset is 1002
			result := make([]int, 0)
			sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 0)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(numLines + numLinesSecond))

			//partition 1 offset is 1
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 1)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(numLinesSecond))

			//partition 2 offset is 0
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 2)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(0))
			//gpdb table count(*)
			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines + numLinesSecond*2))
		})

		It("gpkafka load resumes successfully with two partitions", func() {
			writePartitions := 2
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			KafkaLoaderEndEOF(configFile)

			numLinesSecond := 1001

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			KafkaLoaderEndEOF(configFile)

			//partition  offset is 2002
			historyTable := "gpkafka_tbl_1_column_text_939942f53e04ed854500b91f6cc98435"
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, i)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(numLines + numLinesSecond))
			}

			//gpdb table count(*)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal((numLines + numLinesSecond) * 2))
		})
	})
	Describe("gpkafka load SIGINT and resume", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
		})
		It("gpkafka load resumes successfully when job was aborted by SIGINT", func() {
			writePartitions := 2
			//lines per partition
			numLines := 999
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, jobID, _ := kafkaLoader(configFile)
			waitStatus(jobID, "Running", 10)
			//abort job
			kafkaStop(jobID)
			waitStatus(jobID, "Stopped", 10)
			//resume job
			numLinesSecond := 1
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			KafkaLoaderEndEOF(configFile)
			historyTable := "gpkafka_tbl_1_column_text_939942f53e04ed854500b91f6cc98435"
			//partition 0 offset is 1002
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset)  from %s where partitionid = %d", historyTable, 0)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(numLines + numLinesSecond))
			}

			//gpdb table count(*)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal((numLines + numLinesSecond) * 2))
		})
	})
})
