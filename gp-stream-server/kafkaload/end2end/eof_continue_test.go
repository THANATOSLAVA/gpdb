package end2end

import (
	"fmt"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("kafka loader continues to consumer data after EOF ", func() {
	const kafkaProduceTimeOut time.Duration = 2 * time.Second
	//TODO need a const to record the consumer.Poll timeout.
	const kafkaConsumeTimeOut time.Duration = 1 * time.Second

	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		dropHistoryTables(testdbConn.Connection())
	})

	It("kafka loader consumers new messages after EOF and reading timeout", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		truncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0})
		process, _, buf := kafkaLoader(configFile)
		time.Sleep(kafkaConsumeTimeOut)
		message := "test string"
		writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		gplog.Debug(buf.String())
		process.Kill()
		Expect(result[0]).To(Equal(1))
	})
	It("kafka loader doesn't stop after reading one partition EOF", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := getConfigPath("simple_correct_2_parts.yml")
		config := ParseConfig(configFile)

		truncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0, 1})
		message := "test string"
		//write to partition 0
		writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		process, _, buf := kafkaLoader(configFile)
		time.Sleep(kafkaConsumeTimeOut)
		//wirte to partition 1
		writeToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 1, kafka.OffsetBeginning)
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		gplog.Debug(buf.String())
		process.Kill()
		Expect(result[0]).To(Equal(2))
	})
})
