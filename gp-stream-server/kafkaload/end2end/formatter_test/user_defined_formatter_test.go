package end2end

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka loads data using user defined formatter", func() {
	It("gpkafka load report error as text formatter is not loaded in gpdb", func() {
		numPartitions := 1
		//lines per partition
		numLines := 1
		configFile := GetConfigPath("end2end_test_user_defined_formatter.yml")
		config := ParseConfig(configFile)
		TableAndHistoryTableTeardown(config)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE user_defined_formatter(a boolean,b float8,c char(5), d date);")
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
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
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		output, _ := Loader.KafkaLoaderEndEOF(configFile)
		Expect(strings.Contains(output, "TEXT formatter is not supported!")).To(BeTrue())
	})
})
