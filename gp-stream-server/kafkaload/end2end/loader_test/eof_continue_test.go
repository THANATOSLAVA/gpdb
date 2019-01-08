package load

import (
	"fmt"
	"regexp"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func getMaxEventCountFromLog(output string) int {
	r, _ := regexp.Compile("worker . polled ([0-9]*) events from offset ([0-9]*)")
	matches := r.FindAllString(output, -1)
	if matches == nil {
		Fail("can't get event count from log")
	}
	max := 0
	for _, m := range matches {
		var worker, count, offset int
		fmt.Sscanf(m, "worker %d polled %d events from offset %d",
			&worker, &count, &offset)
		if max < count {
			max = count
		}
	}
	return max
}

func getMaxMsgCountFromLog(output string) int {
	r, _ := regexp.Compile("worker . put ([0-9]*) messages")
	matches := r.FindAllString(output, -1)
	if matches == nil {
		Fail("can't get msg count from log")
	}
	max := 0
	for _, m := range matches {
		var worker, count int
		fmt.Sscanf(m, "worker %d put %d messages",
			&worker, &count)
		if max < count {
			max = count
		}
	}
	return max
}

//TODO: need to stop the test job
var _ = Describe("kafka loader continues to consumer data after EOF ", func() {
	const kafkaProduceTimeOut time.Duration = 2 * time.Second
	//TODO need a const to record the consumer.Poll timeout.
	const kafkaConsumeTimeOut time.Duration = 1 * time.Second

	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn.Connection())
	})

	It("kafka loader consumes new messages after EOF and reading timeout", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		TruncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0})
		ctrl := Loader.KafkaLoader(configFile)
		jobID := ctrl.JobID()
		time.Sleep(kafkaConsumeTimeOut)
		message := "test string"
		WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		gplog.Debug("write topic success")
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(1))
		KafkaStop(jobID)
	})
	It("kafka loader doesn't stop after reading one partition EOF", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_2_parts.yml")
		config := ParseConfig(configFile)

		TruncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0, 1})
		message := "test string"
		//write to partition 0
		WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		ctrl := Loader.KafkaLoader(configFile)
		jobID := ctrl.JobID()
		time.Sleep(kafkaConsumeTimeOut)
		//wirte to partition 1
		WriteToTopic([]string{message}, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 1, kafka.OffsetBeginning)
		time.Sleep(kafkaProduceTimeOut)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(2))
		KafkaStop(jobID)
	})
	It("kafka loader consumes multiple EOF in single batch", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_3s_timeout.yml")
		config := ParseConfig(configFile)
		TruncateTopic(config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, []int32{0})
		ctrl := Loader.KafkaLoader(configFile)
		jobID := ctrl.JobID()

		messageSize := 30
		messages := make([]string, messageSize)
		for i := 0; i < messageSize; i++ {
			messages[i] = fmt.Sprintf("test string%v", i)
		}
		WriteToTopicWithInterval(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning, time.Millisecond*100)

		time.Sleep(kafkaConsumeTimeOut)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, "SELECT count(*) from tbl_1_column_text;")
		Expect(result[0]).To(Equal(messageSize))
		KafkaStop(jobID)
		//TODO: get eventCount from gpss log?
		//		eventCount := getMaxEventCountFromLog(output)
		//		msgCount := getMaxMsgCountFromLog(output)
		//		flag := eventCount-msgCount > 1
		//		Expect(flag).To(BeTrue())
	})
})
