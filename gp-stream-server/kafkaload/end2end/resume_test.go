package end2end

import (
	"fmt"
	"syscall"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpkafka load resume", func() {
	Describe("gpkafka load resume end at eof", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})

		It("gpkafka load resumes successfully with one partition has no data first time", func() {
			numPartitions := 3
			writePartitions := 1
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			kafkaLoaderEndEOF(configFile)
			writePartitions = 2
			numLinesSecond := 1

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			kafkaLoaderEndEOF(configFile)
			historyTable := "gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783"
			//partition 0 offset is 1002
			result := make([]int, 0)
			sql := fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, 0)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(numLines + numLinesSecond))

			//partition 1 offset is 1
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, 1)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(numLinesSecond))

			//partition 2 offset is 0
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, 2)
			testdbConn.Connection().Select(&result, sql)
			Expect(result[0]).To(Equal(0))
			//gpdb table count(*)
			result = make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines + numLinesSecond*2))
		})

		It("gpkafka load resumes successfully with two partitions", func() {
			numPartitions := 2
			writePartitions := 2
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			kafkaLoaderEndEOF(configFile)

			numLinesSecond := 1001

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			kafkaLoaderEndEOF(configFile)

			//partition  offset is 2002
			historyTable := "gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783"
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, i)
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
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})
		It("gpkafka load resumes successfully when job was aborted by SIGINT", func() {
			numPartitions := 2
			writePartitions := 2
			//lines per partition
			numLines := 999
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
			config := kafkaload.ParseConfig(configFile)

			createTopic(config.Kafka.Input.Source.Topic, numPartitions)
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			process, _, buf := kafkaLoader(configFile)

			//abort job
			process.Signal(syscall.SIGINT)
			process.Wait()
			gplog.Debug(buf.String())

			//resume job
			numLinesSecond := 1
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			kafkaLoaderEndEOF(configFile)
			historyTable := "gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783"
			//partition 0 offset is 1002
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) from %s where partitionid = %d", historyTable, 0)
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
