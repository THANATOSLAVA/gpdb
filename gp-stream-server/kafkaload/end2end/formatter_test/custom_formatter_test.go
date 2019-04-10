package end2end

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
)

var _ = Describe("gpkafka loads custom format data from kakfa", func() {
	It("gpkafka loads fixedwidth data successfully", func() {
		testhelper.AssertQueryRuns(TestdbConn.Connection(), `
		CREATE OR REPLACE FUNCTION fixedwidth_in() RETURNS record
		AS '$libdir/fixedwidth.so', 'fixedwidth_in'
		LANGUAGE C STABLE;`)
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS fixedwidth;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_fixedwidth_dadb817e495832411f1da9e6a364dfbc;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE fixedwidth(a int, b text, c double precision);")
		configFile := GetConfigPath("end2end_test_custom_format_fixedwidth.yml")
		config := kafkaconfig.ParseConfig(configFile)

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

		Loader.KafkaLoaderEndEOF(configFile)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, "SELECT count(*) from fixedwidth;")
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})

	It("gpkafka loads custom format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS delimited;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_delimited_6ae98d02b2807f0aa5b5c9c668c982e4;")
		testhelper.AssertQueryRuns(TestdbConn.Connection(), "CREATE TABLE delimited(a boolean,b float8,c char(5), d date);")

		configFile := GetConfigPath("end2end_test_custom_format.yml")
		config := kafkaconfig.ParseConfig(configFile)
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

				message := b.String()

				var data bytes.Buffer
				data.WriteString(format.DelimitedMagic)
				binary.Write(&data, binary.LittleEndian, uint32(len(message)))
				data.WriteString(message)
				messages[j] = data.String()
			}
			WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		Loader.KafkaLoaderEndEOF(configFile)
		result := make([]int, 0)
		TestdbConn.Connection().Select(&result, "SELECT count(*) from delimited;")
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})
})
