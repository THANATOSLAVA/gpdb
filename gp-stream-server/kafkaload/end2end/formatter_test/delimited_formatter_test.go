package end2end

import (
	"bytes"
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka loads delimited format data from kakfa", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS delimited;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_delimited_6ae98d02b2807f0aa5b5c9c668c982e4;")
	})

	It("gpkafka loads delimited format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE delimited(a boolean,b float8,c char(5), d date);")

		configFile := GetConfigPath("end2end_test_delimited.yml")
		config := ParseConfig(configFile)

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

		delimiter := ",,,"
		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				var b bytes.Buffer
				b.WriteString(fmt.Sprint((j % 2) == 0))
				b.WriteString(delimiter)
				b.WriteString(fmt.Sprint(4.33))
				b.WriteString(delimiter)
				b.WriteString(fmt.Sprint(j))
				b.WriteString(delimiter)
				b.WriteString("1/8/1999")
				messages[j] = b.String()
			}
			WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
		}
		Loader.KafkaLoaderEndEOF(configFile)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, "SELECT count(*) from delimited;")
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})
})
