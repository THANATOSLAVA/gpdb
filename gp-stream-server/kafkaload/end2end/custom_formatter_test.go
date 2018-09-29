package end2end

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pivotal/gp-stream-server/kafkaload/format"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpkafka loads custom format data from kakfa", func() {
	It("gpkafka loads fixedwidth data successfully", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), `
		CREATE OR REPLACE FUNCTION fixedwidth_in() RETURNS record
		AS '$libdir/fixedwidth.so', 'fixedwidth_in'
		LANGUAGE C STABLE;`)
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS fixedwidth;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_fixedwidth_c5186cf66fc9b9128fd08ab1717f32d7;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE fixedwidth(a int, b text, c double precision);")
		configFile := getConfigPath("end2end_test_custom_format_fixedwidth.yml")
		config := common.ParseConfig(configFile)

		numPartitions := 3
		numLines := 1032
		createTopic(config.Kafka.Input.Source.Topic, numPartitions)
		for i := 0; i < numPartitions; i++ {
			messages := make([]string, numLines)
			for j := 0; j < numLines; j++ {
				messages[j] = fmt.Sprintf("%-10d%-20s%-20f\n", j, "message", math.Pi*float64(j))
			}
			writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}

		kafkaLoaderEndEOF(configFile)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, "SELECT count(*) from fixedwidth;")
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})

	It("gpkafka loads custom format data successfully ", func() {
		numPartitions := 3
		//lines per partition
		numLines := 1032
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS delimited;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_delimited_16a7dcd8e346be6307b04d6c7966b716;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE delimited(a boolean,b float8,c char(5), d date);")

		configFile := getConfigPath("end2end_test_custom_format.yml")
		config := common.ParseConfig(configFile)
		createTopic(config.Kafka.Input.Source.Topic, numPartitions)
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
			writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		kafkaLoaderEndEOF(configFile)
		result := make([]int, 0)
		testdbConn.Connection().Select(&result, "SELECT count(*) from delimited;")
		Expect(len(result)).To(Equal(1))
		Expect(result[0]).To(Equal(numLines * numPartitions))
	})
})
