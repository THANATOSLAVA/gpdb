package load

import (
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka load resume", func() {
	Describe("gpkafka load resume end at eof", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})

		It("gpkafka load resumes successfully with one partition has no data first time", func() {
			writePartitions := 1
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct_3_parts.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			writePartitions = 2
			numLinesSecond := 1

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			htp := config.NewDefaultHistoryTableProvider()
			historyTable := htp.GetHistoryTable()
			//partition 0 offset is 1002
			result := make([]int, 0)
			sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 0)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			Expect(result[0]).To(Equal(numLines + numLinesSecond))

			//partition 1 offset is 1
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 1)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			Expect(result[0]).To(Equal(numLinesSecond))

			//partition 2 offset is 0
			result = make([]int, 0)
			sql = fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 2)
			Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
			Expect(result[0]).To(Equal(0))
			//gpdb table count(*)
			result = make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal(numLines + numLinesSecond*2))
		})

		It("gpkafka load resumes successfully with two partitions", func() {
			writePartitions := 2
			//lines per partition
			numLines := 1001
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())

			numLinesSecond := 1001

			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			//partition  offset is 2002
			htp := config.NewDefaultHistoryTableProvider()
			historyTable := htp.GetHistoryTable()
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, i)
				Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
				Expect(result[0]).To(Equal(numLines + numLinesSecond))
			}

			//gpdb table count(*)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal((numLines + numLinesSecond) * 2))
		})
	})
	Describe("gpkafka load SIGINT and resume", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(TestdbConn)
		})
		It("gpkafka load resumes successfully when job was aborted by SIGINT", func() {
			writePartitions := 2
			//lines per partition
			numLines := 999
			testString := "test string"

			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLines)
				for j := 0; j < numLines; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			ctrl := Loader.KafkaLoader(configFile)
			defer func() {
				_, err := ctrl.Wait()
				Expect(err).To(Succeed())
			}()
			jobID := ctrl.JobID()
			WaitStatus(jobID, job.JobRunningMsg, 10)
			//abort job
			_, err := KafkaStop(jobID)
			Expect(err).To(Succeed())
			WaitStatus(jobID, job.JobStoppedMsg, 10)
			//resume job
			numLinesSecond := 1
			for i := 0; i < writePartitions; i++ {
				messages := make([]string, numLinesSecond)
				for j := 0; j < numLinesSecond; j++ {
					messages[j] = fmt.Sprintf("%s_part:%d_line:%d", testString, i, j)
				}
				WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			_, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			htp := config.NewDefaultHistoryTableProvider()
			historyTable := htp.GetHistoryTable()
			//partition 0 offset is 1002
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset)  from %s where partitionid = %d", historyTable, 0)
				Expect(TestdbConn.Select(&result, sql)).Should(Succeed())
				Expect(result[0]).To(Equal(numLines + numLinesSecond))
			}

			//gpdb table count(*)
			result := make([]int, 0)
			_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal((numLines + numLinesSecond) * 2))
		})
	})
})
