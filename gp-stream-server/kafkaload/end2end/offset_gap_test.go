package end2end

import (
	"strings"
	"syscall"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpkafka end to end integration tests", func() {
	Describe("kafka earliest offset is not zero, no db history", func() {
		It("consume from earliest", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_597d7dc4a2fbf81efac60f8260981cea")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			config := common.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1)
			writeToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)

			kafkaLoaderEndEOF(configFile)
			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(result[0]).To(Equal("2"))
		})
	})

	Describe("kafka earliest offset is greater than db history", func() {
		BeforeEach(func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP EXTERNAL TABLE IF EXISTS gpkafkaloadext_597d7dc4a2fbf81efac60f8260981cea")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783")
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		})
		It("report error", func() {
			errorMesage := "Offset gap detected"
			configFile := getConfigPath("simple_correct.yml")
			config := common.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 1)
			writeToTopic([]string{"1"}, source.Brokers, source.Topic, 0, 0)
			kafkaLoaderEndEOF(configFile)

			writeToTopic([]string{"2"}, source.Brokers, source.Topic, 0, 0)
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{"3"}, source.Brokers, source.Topic, 0, 0)

			output, err := kafkaLoaderEndEOF(configFile)
			Expect(err).ShouldNot(BeNil())
			Expect(strings.Contains(output, errorMesage)).To(BeTrue())

			result := make([]string, 0)
			testdbConn.Connection().Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
			Expect(len(result)).To(Equal(1))
			Expect(result[0]).To(Equal("1"))
		})

		It("force resume from earlist", func() {
			configFile := getConfigPath("simple_correct.yml")
			config := common.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 2)
			writeToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			kafkaLoaderEndEOF(configFile)

			writeToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			truncateTopic(source.Brokers, source.Topic, []int32{0})
			writeToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
			kafkaLoaderForceEarliestEndEOF(configFile)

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
			configFile := getConfigPath("simple_correct.yml")
			config := common.ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			createTopic(source.Topic, 2)
			writeToTopic([]string{"0-1"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-1"}, source.Brokers, source.Topic, 1, 0)
			kafkaLoaderEndEOF(configFile)

			writeToTopic([]string{"0-2"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-2"}, source.Brokers, source.Topic, 1, 0)
			truncateTopic(source.Brokers, source.Topic, []int32{0})

			process, _, buf := kafkaLoaderForceLatest(configFile)
			time.Sleep(time.Second)
			writeToTopic([]string{"0-3"}, source.Brokers, source.Topic, 0, 0)
			writeToTopic([]string{"1-3"}, source.Brokers, source.Topic, 1, 0)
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

})
