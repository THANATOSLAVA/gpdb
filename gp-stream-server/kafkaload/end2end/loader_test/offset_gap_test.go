package load

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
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
			config := ParseConfigForTest(configFile)

			source := &config.Source
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)

			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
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
			offsetErr := kafkaload.ErrOffsetGapDetected
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"3"}, source.Brokers, source.Topic, 0, 0)
			output, _ := Loader.KafkaLoaderEndEOF(configFile)
			Expect(strings.Contains(output, offsetErr.Error())).To(BeTrue())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal("1"))
		})

		It("force resume from earliest", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			_, err = Loader.KafkaLoaderEndEOF(configFile, ForceEarliest())
			Expect(err).To(Succeed())

			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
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
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			WriteToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())

			WriteToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			_, err = Loader.KafkaLoaderEndEOF(configFile, ForceLatest())
			Expect(err).To(Succeed())

			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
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

		It("input timstamp is within earliest and latest of kafka", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			inputData0 := []string{"0-1", "1-1"}
			inputData1 := []string{"0-2", "1-2"}
			partitions := []int32{0, 1}
			TruncateTopic(source.Brokers, source.Topic, partitions)
			for i, d := range inputData0 {
				WriteToTopic([]string{d}, source.Brokers, source.Topic, partitions[i], 0)
			}
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			// a func like Wait() invoked in KafkaLoaderEndEOF has a bug that it maybe return before the data loaded into db
			// the time Sleep is a temporary method to make sure that the input is later than the time data loaded into db
			time.Sleep(time.Second * 2) // check the job finish logic
			input := strconv.Itoa(int(time.Now().Unix())) + "000"
			for i, d := range inputData1 {
				WriteToTopic([]string{d}, source.Brokers, source.Topic, partitions[i], 0)
			}
			_, err = Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			_, err = Loader.KafkaLoaderEndEOF(configFile, ForceTimestamp(input))
			Expect(err).To(Succeed())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			fmt.Printf("got result: %v\n", result)
			want := append(append(inputData0, inputData1...), inputData1...)
			sort.Strings(want)
			Expect(result).To(Equal(want))
		})

		It("input timstamp is earlier than kafka earliest", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			input := strconv.Itoa(int(time.Now().Unix())) + "000"
			time.Sleep(time.Second * 2) // make sure input is earlier
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			inputData := []string{"0-1", "1-1", "0-2", "1-2"}
			partitions := []int32{0, 1, 0, 1}
			for i, d := range inputData {
				WriteToTopic([]string{d}, source.Brokers, source.Topic, partitions[i], 0)
			}
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			_, err = Loader.KafkaLoaderEndEOF(configFile, ForceTimestamp(input))
			Expect(err).To(Succeed())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			fmt.Printf("got result: %v\n", result)
			want := append(inputData, inputData...)
			sort.Strings(want)
			Expect(result).To(Equal(want))
		})

		It("input timstamp is later than kafka latest", func() {
			configFile := GetConfigPath("simple_correct_2_parts.yml")
			config := ParseConfigForTest(configFile)
			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
			inputData := []string{"0-1", "1-1", "0-2", "1-2"}
			partitions := []int32{0, 1, 0, 1}
			for i, d := range inputData {
				WriteToTopic([]string{d}, source.Brokers, source.Topic, partitions[i], 0)
			}
			_, err := Loader.KafkaLoaderEndEOF(configFile)
			Expect(err).To(Succeed())
			time.Sleep(time.Second * 2) // make sure input is later
			input := strconv.Itoa(int(time.Now().Unix())) + "000"
			_, err = Loader.KafkaLoaderEndEOF(configFile, ForceTimestamp(input))
			Expect(err).To(Succeed())
			result := make([]string, 0)
			_ = TestdbConn.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			fmt.Printf("got result: %v\n", result)
			sort.Strings(inputData)
			Expect(result).To(Equal(inputData))
		})
	})

})
