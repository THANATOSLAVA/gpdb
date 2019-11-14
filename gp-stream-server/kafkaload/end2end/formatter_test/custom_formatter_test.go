package end2end

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka loads custom format data from kakfa", func() {
	It("gpkafka loads fixedwidth data successfully", func() {
		configFile := GetConfigPath("end2end_test_custom_format_fixedwidth.yml")
		config := ParseConfigForTest(configFile)
		testhelper.AssertQueryRuns(TestdbConn, `
		CREATE OR REPLACE FUNCTION fixedwidth_in() RETURNS record
		AS '$libdir/fixedwidth.so', 'fixedwidth_in'
		LANGUAGE C STABLE;`)
		TableAndHistoryTableTeardown(config)
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE fixedwidth(a int, b text, c double precision);")

		numPartitions := 3
		numLines := 1032
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%-10d%-20s%-20f\n", j, "message", math.Pi*float64(j))
			}
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}

		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT count(*) from fixedwidth;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})

	It("gpkafka loads custom format data successfully ", func() {
		configFile := GetConfigPath("end2end_test_custom_format.yml")
		config := ParseConfigForTest(configFile)
		TableAndHistoryTableTeardown(config)
		numPartitions := 3
		//lines per partition
		numLines := 1032
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE delimited(a boolean,b float8,c char(5), d date);")

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})

		var fakeMagic = format.DelimitedMagic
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

				message := b.String()

				var data bytes.Buffer
				data.WriteString(fakeMagic)
				err := binary.Write(&data, binary.LittleEndian, uint32(len(message)))
				Expect(err).To(BeNil())
				data.WriteString(message)
				messages[j] = data.String()
			}
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		_, err := Loader.KafkaLoaderEndEOF(configFile)
		Expect(err).To(BeNil())
		result := make([]int, 0)
		err = TestdbConn.Select(&result, "SELECT count(*) from delimited;")
		Expect(err).To(BeNil())
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})
})
