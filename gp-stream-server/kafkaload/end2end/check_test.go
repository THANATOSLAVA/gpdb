package end2end

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/kafkaload"
	"github.com/pkg/errors"
)

var _ = Describe("gpkafka check", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(testdbConn.Connection())
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP SCHEMA IF EXISTS test_schema CASCADE;")
	})

	It("check prints empty result if history table doesn't exist", func() {
		configFile := getConfigPath("simple_correct.yml")
		output, err := kafkaCheck(configFile, "latest")
		if err != nil {
			Fail(err.Error())
		}
		Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
	})

	It("check prints latest history records", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct_3_parts.yml")
		config := ParseConfig(configFile)
		partitions := 3

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1, 2})
		messages := []string{"aaa", "bbb", "ccc"}
		for i := 0; i < partitions; i++ {
			WriteToTopic(messages[0:i+1], source.Brokers,
				source.Topic, int32(i), kafka.OffsetBeginning)
		}
		start := time.Now()
		output, err := KafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}
		duration := time.Since(start)

		output, err = kafkaCheck(configFile, "latest")
		if err != nil {
			Fail(err.Error())
		}
		gplog.Debug("check results \n %v", output)
		Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
		lines := strings.Split(output, "\n")
		if len(lines) < partitions+1 {
			Fail("invalid table output")
		} else {
			for i := 0; i < partitions; i++ {
				record, err := ParseHistoryRecord(lines[i+1])
				if err != nil {
					Fail(err.Error())
				}
				Expect(record.PartitionID == int32(i)).To(BeTrue())
				Expect(record.EndOffset-record.BeginOffset == int64(i+1)).To(BeTrue())

				d := record.EndTime.Sub(record.StartTime)
				Expect(d < duration).To(BeTrue())
			}
		}
	})

	It("check prints all history records", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("end2end_check_all.yml")
		config := ParseConfig(configFile)
		partitions := 2
		numLines := 350 // batch size is 200

		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0, 1})
		// send message to partition 0
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 0, j)
		}
		WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		//load partition 0 messages into gpdb, 2 batches
		_, err := KafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}

		// send message to partition 1
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 1, j)
		}
		WriteToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 1, kafka.OffsetBeginning)
		//load partition 1 messages into gpdb, 2 batches
		_, err = KafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}

		output, err := kafkaCheck(configFile, "all")
		if err != nil {
			Fail(err.Error())
		}
		gplog.Debug("check results \n %v", output)
		Expect(strings.Contains(output, "PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")).To(BeTrue())
		lines := strings.Split(output, "\n")

		// remove empty lines
		for {
			l := len(lines)
			if lines[l-1] == "" {
				lines = lines[:l-1]
			} else {
				break
			}
		}

		Expect(len(lines) == partitions*2+1).To(BeTrue())
	})
})

func ParseHistoryRecord(line string) (*kafkaload.HistoryRecordV1, error) {
	//PartitionID, StartTime, EndTime, BeginOffset, EndOffset
	columns := strings.Split(line, "\t")
	record := &kafkaload.HistoryRecordV1{}
	var err error

	if len(columns) < 5 {
		gplog.Fatal(errors.Errorf("Invalid columns:%s", line), "")
	}
	gplog.Info("partitionID is %v", columns[0])
	partitionID, err := strconv.Atoi(columns[0])
	record.PartitionID = int32(partitionID)
	gplog.FatalOnError(err, "PartitionID is invalid")
	record.StartTime, err = time.Parse(time.RFC3339, columns[1])
	gplog.FatalOnError(err, "StartTime is invalid")
	record.EndTime, err = time.Parse(time.RFC3339, columns[2])
	gplog.FatalOnError(err, "EndTime is invalid")
	record.BeginOffset, err = strconv.ParseInt(columns[3], 10, 64)
	gplog.FatalOnError(err, "BeginOffset is invalid")
	record.EndOffset, err = strconv.ParseInt(columns[4], 10, 64)
	gplog.FatalOnError(err, "EndOffset is invalid")

	return record, nil
}
