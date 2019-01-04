package gpkafka_end2end

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/operating"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafkload end to end integration tests", func() {
	Describe("gpkafkaload normal tests", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			DropHistoryTables(testdbConn.Connection())
		})

		It("gpkafkaload can load multiple lines of data from kafka to GPDB", func() {
			numLines := 2500
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)

			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf("%s: %d", testString, i)
			}
			KafkaWriteMessages(messages, config)

			_, err := gpkafkaLoaderEndEOF(configFile)
			Expect(err).Should(BeNil())

			result := make([]int, 0)
			testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", testString))
			Expect(result[0]).To(Equal(numLines))
		})
	})
	Describe("kafka earliest offset is not zero, no db history", func() {
		It("consume from earliest", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)

			gpkafkaLoaderEndEOF(configFile)
			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(result[0]).To(Equal("2"))
		})
	})

	Describe("kafka earliest offset is greater than db history", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(testdbConn.Connection())
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("report error", func() {
			errorMesage := "Offset gap detected"
			configFile := getConfigPath("simple_correct.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			gpkafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"3"}, source.Brokers, source.Topic, 0, 0)

			output, _ := gpkafkaLoaderEndEOF(configFile)
			//Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal("1"))
		})

		It("force resume from earlist", func() {
			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			gpkafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			gpkafkaLoaderForceEarliestEndEOF(configFile)

			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(5))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-3"))
			Expect(result[2]).To(Equal("1-1"))
			Expect(result[3]).To(Equal("1-2"))
			Expect(result[4]).To(Equal("1-3"))
		})

		It("force resume from latest", func() {
			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			gpkafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			process, _, buf := gpkafkaLoaderForceLatest(configFile)
			time.Sleep(time.Second)
			WriteToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			time.Sleep(time.Second)
			process.Signal(syscall.SIGINT)
			_, err := process.Wait()
			gplog.Debug(buf.String())
			Expect(err).To(BeNil())

			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(5))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-3"))
			Expect(result[2]).To(Equal("1-1"))
			Expect(result[3]).To(Equal("1-2"))
			Expect(result[4]).To(Equal("1-3"))
		})
	})

	Describe("kafka loader stops after receiving Ctrl+C", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})

		It("kafka loader exits after receiving Ctrl+C", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("simple_correct_2_parts.yml")
			config := ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			partitions := 2
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})

			message := "test string"
			//write message to each partition
			for i := 0; i < partitions; i++ {
				WriteToTopic([]string{message}, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
			}
			process, _, buf := gpkafkaLoader(configFile)
			//send SIGINT
			process.Signal(syscall.SIGINT)

			c := make(chan int)
			var state *os.ProcessState

			go func() {
				state, _ = process.Wait()
				c <- 0
			}()
			select {
			case <-c:
				output := buf.String()
				gplog.Debug(output)
				Expect(state).ToNot(BeNil())
				Expect(state.Exited()).To(BeTrue())
				Expect(state.Success()).To(BeTrue())
				Expect(strings.Contains(output, "Operation is interrupted by user, exit")).To(BeTrue())
			case <-time.After(time.Second * 3):
				process.Kill()
				Fail("timeout")
			}
		})
	})

	Describe("gpkafka load SIGINT and resume", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
		})
		It("gpkafka load resumes successfully when job was aborted by SIGINT", func() {
			writePartitions := 2
			//lines per partition
			numLines := 999
			testString := "test string"

			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

			configFile := getConfigPath("end2end_test_multi_partitions.yml")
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
			process, _, buf := gpkafkaLoader(configFile)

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
				WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
			}
			gpkafkaLoaderEndEOF(configFile)
			historyTable := "gpkafka_tbl_1_column_text_5efa3771790fda0c0fbd5e4868c3454b"
			//partition 0 offset is 1002
			for i := 0; i < writePartitions; i++ {
				result := make([]int, 0)
				sql := fmt.Sprintf("select max(endoffset) - min(beginoffset) from %s where partitionid = %d", historyTable, 0)
				testdbConn.Connection().Select(&result, sql)
				Expect(result[0]).To(Equal(numLines + numLinesSecond))
			}

			//gpdb table count(*)
			result := make([]int, 0)
			testdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
			Expect(result[0]).To(Equal((numLines + numLinesSecond) * 2))
		})
	})

	Describe("gpkafka command log dir test", func() {
		It("gpkafka load log to /tmp", func() {
			var gpkafkaLogDir = "/tmp/gpkafka/"
			os.Remove(gpkafkaLogDir)
			err := os.MkdirAll(gpkafkaLogDir, 0755)
			Expect(err).Should(BeNil())
			command := exec.Command(gpkafkaPath, "load", "--log-dir", gpkafkaLogDir, "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Failed to read config file \"xx\": open xx: no such file or directory")).To(BeTrue())
			timestamp := operating.System.Now().Format("20060102")
			filename := fmt.Sprintf("%sgpkafka_%s.log", gpkafkaLogDir, timestamp)
			_, err = os.Stat(filename)
			Expect(err).Should(BeNil())
		})
	})
})
