package end2end

import (
	"bytes"
	"crypto/md5"
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka loads binary format data from kakfa", func() {
	It("gpkafka loads binary format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		configFile := GetConfigPath("end2end_test_binary.yml")
		config := ParseConfigForTest(configFile)
		TableAndHistoryTableTeardown(config)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE binary_tbl(b int, a bytea);")
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				var b bytes.Buffer
				b.WriteString(fmt.Sprint(j))
				b.WriteString("ab")
				b.WriteByte('\x07')
				messages[j] = b.String()
			}
			WriteToTopic(messages, source.Brokers, source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]string, 0)
		err = TestdbConn.Select(&result, "SELECT a from binary_tbl order by a;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(3096))
		h := md5.New()
		for i := 0; i < len(result); i++ {
			h.Write([]byte(result[i]))
		}
		bs := h.Sum(nil)
		Expect(fmt.Sprintf("%x", bs)).To(Equal("8fbf186f96d4dc4755eec330ac6ef6ff"))

	})
})
