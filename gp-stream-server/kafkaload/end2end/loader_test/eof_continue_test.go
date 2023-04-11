package load

import (
	"fmt"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

// TODO: need to stop the test job
var _ = Describe("kafka loader continues to consumer data after EOF ", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
	})

	It("kafka loader consumes new messages after EOF and reading timeout", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		baseoffset := GetPartitionOffset(source.Brokers, source.Topic, 0)

		ctrl := Loader.KafkaLoader(configFile)
		WaitForKafkaPartitionEOF(ctrl.JobName(), 0, baseoffset)

		message := "test string"
		WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		WaitForKafkaPartitionEOF(ctrl.JobName(), 0, baseoffset+1)
		o, err := ctrl.Wait()
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))
		Expect(result[0]).To(Equal(1))
	})
	It("kafka loader doesn't stop after reading one partition EOF", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_2_parts.yml")
		config := ParseConfigForTest(configFile)

		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
		baseoffset0 := GetPartitionOffset(source.Brokers, source.Topic, 0)
		baseoffset1 := GetPartitionOffset(source.Brokers, source.Topic, 1)
		message := "test string"
		//write to partition 0
		WriteToTopic([]string{message}, source.Brokers, source.Topic, 0, kafka.OffsetBeginning)
		ctrl := Loader.KafkaLoader(configFile)
		WaitForKafkaPartitionEOF(ctrl.JobName(), 0, baseoffset0+1)

		//write to partition 1
		WriteToTopic([]string{message}, source.Brokers, source.Topic, 1, kafka.OffsetBeginning)
		WaitForKafkaPartitionEOF(ctrl.JobName(), 1, baseoffset1+1)
		o, err := ctrl.Wait()
		Expect(err).To(BeNil(), o)

		result := make([]int, 0)
		_ = TestdbConn.Select(&result, fmt.Sprintf("SELECT count(*) from tbl_1_column_text where c1 like '%%%s%%';", message))

		if result[0] != 2 {
			Fail("Invalid message count")
		}
	})
	It("kafka loader consumes multiple EOF in single batch", func() {
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		configFile := GetConfigPath("simple_correct_3s_timeout.yml")
		config := ParseConfigForTest(configFile)
		source := &config.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		baseoffset := GetPartitionOffset(source.Brokers, source.Topic, 0)

		ctrl := Loader.KafkaLoader(configFile)

		messageSize := 10
		messages := make([]string, messageSize)
		for i := 0; i < messageSize; i++ {
			messages[i] = fmt.Sprintf("test string%v", i)
		}

		WriteToTopicWithInterval(messages, source.Brokers, source.Topic, 0, kafka.OffsetBeginning, time.Millisecond*100)
		WaitForKafkaPartitionEOF(ctrl.JobName(), 0, baseoffset+int64(messageSize))

		o, err := ctrl.Wait()
		Expect(err).To(BeNil(), o)
		result := make([]int, 0)
		_ = TestdbConn.Select(&result, "SELECT count(*) from tbl_1_column_text;")
		Expect(result[0]).To(Equal(messageSize))
	})
})
