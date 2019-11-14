package end2end

import (
	"bytes"
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka loads delimited format data from kakfa", func() {
	It("gpkafka loads delimited format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		configFile := GetConfigPath("end2end_test_delimited.yml")
		config := ParseConfigForTest(configFile)
		TableAndHistoryTableTeardown(config)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE delimited(a boolean,b float8,c char(5), d date);")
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
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT count(*) from delimited;")
		Expect(err).To(BeNil())
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})
})
