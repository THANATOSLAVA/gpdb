package load

import (
	"strings"
	//	"syscall"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	Describe("kafka earliest offset is not zero, no db history", func() {
		It("consume from earliest", func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(TestdbConn.Connection())
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct.yml")
			config := kafkaconfig.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			WriteToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			TruncateTopic(source.Brokers, source.Topic, []int32{0})
			WriteToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)

			Loader.KafkaLoaderEndEOF(configFile)
			result := make([]string, 0)
			TestdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(result[0]).To(Equal("2"))
		})
	})

	Describe("kafka earliest offset is greater than db history", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_14383348a3686a5de2f551134926cb54")
			DropHistoryTables(TestdbConn.Connection())
			testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("report error", func() {
			errorMesage := "Offset gap detected"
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
			//Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			result := make([]string, 0)
			TestdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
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
			TestdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(5))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-3"))
			Expect(result[2]).To(Equal("1-1"))
			Expect(result[3]).To(Equal("1-2"))
			Expect(result[4]).To(Equal("1-3"))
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

			ctrl := Loader.KafkaLoader(configFile, ForceLatest())
			gplog.Info("start job")
			time.Sleep(time.Second)
			WriteToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			WriteToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			time.Sleep(time.Second)
			_, err := ctrl.Wait()
			Expect(err).To(BeNil())

			result := make([]string, 0)
			TestdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(5))
			Expect(result[0]).To(Equal("0-1"))
			Expect(result[1]).To(Equal("0-3"))
			Expect(result[2]).To(Equal("1-1"))
			Expect(result[3]).To(Equal("1-2"))
			Expect(result[4]).To(Equal("1-3"))
		})
	})

})
