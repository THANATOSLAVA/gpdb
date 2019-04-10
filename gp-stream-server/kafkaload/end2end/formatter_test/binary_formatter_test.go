package end2end

import (
	"bytes"
	"crypto/md5"
	"fmt"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("gpkafka loads binary format data from kakfa", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS binary_tbl;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_binary_tbl_40a2d09b940f8057c393c89ea3fe0f35;")
	})

	It("gpkafka loads binary format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE binary_tbl(b int, a bytea);")

		configFile := GetConfigPath("end2end_test_binary.yml")
		config := ParseConfig(configFile)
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
		Loader.KafkaLoaderEndEOF(configFile)
		result := make([]string, 0)
		TestdbConn.Connection().Select(&result, "SELECT a from binary_tbl order by a;")
		Expect(len(result)).To(Equal(3096))
		h := md5.New()
		for i := 0; i < len(result); i++ {
			h.Write([]byte(result[i]))
		}
		bs := h.Sum(nil)
		Expect(fmt.Sprintf("%x", bs)).To(Equal("8fbf186f96d4dc4755eec330ac6ef6ff"))

	})
})
