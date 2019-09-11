package load

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	Describe("kafka earliest offset is not zero, no db history", func() {
		It("consume from earliest", func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn, "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)

			Loader.KafkaLoaderEndEOF(configFile)
			result := make([]string, 0)
			TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(result[0]).To(Equal("2"))
		})
	})

	Describe("kafka earliest offset is greater than db history", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn, "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("report error", func() {
			err := kafkaload.ErrOffsetGapDetected
			configFile := GetConfigPath("simple_correct.yml")
			config := kafkaconfig.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			Loader.KafkaLoaderEndEOF(configFile)
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"3"}, source.Brokers, source.Topic, 0, 0)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, err.Error())).To(BeTrue())
			result := make([]string, 0)
			TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal("1"))
		})

		It("force resume from earlist", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			Loader.KafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			Loader.KafkaLoaderEndEOF(configFile, ForceEarliest())

			result := make([]string, 0)
			TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(6))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-3"))
			Expect(result[2]).To(Equal("1-1"))
			Expect(result[3]).To(Equal("1-1"))
			Expect(result[4]).To(Equal("1-2"))
			Expect(result[5]).To(Equal("1-3"))
		})

		It("force resume from latest", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			Loader.KafkaLoaderEndEOF(configFile)

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			Loader.KafkaLoaderEndEOF(configFile, ForceLatest())

			result := make([]string, 0)
			TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(2))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("1-1"))
		})
	})

	Describe("force resume from specifical timestamp", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn, "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(TestdbConn)
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})

		//longLongAgo := time.Date(2012, time.October, 23, 0, 0, 0, 0, time.UTC) // the day kafka opens source
		It("input timstamp is within earliest and latest of kafka", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := kafkaconfig.ParseConfig(configFile)
			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			Loader.KafkaLoaderEndEOF(configFile)
			input := strconv.Itoa(int(time.Now().Unix())) + "000"
			time.Sleep(time.Second * 2)
			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			Loader.KafkaLoaderEndEOF(configFile)
			output, _ := Loader.KafkaLoaderEndEOF(configFile, ForceTimestamp(input))
			fmt.Printf("got output: %v\n", output)
			result := make([]string, 0)
			TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(6))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-2"))
			Expect(result[2]).To(Equal("0-2"))
			Expect(result[3]).To(Equal("1-1"))
			Expect(result[4]).To(Equal("1-2"))
			Expect(result[5]).To(Equal("1-2"))
		})
	})

})
