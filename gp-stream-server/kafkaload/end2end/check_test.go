package end2end

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/greenplum-db/gpss/utils/db"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

var _ = Describe("gpkafka check", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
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
		configFile := getConfigPath("simple_correct.yml")
		config := kafkaload.ParseConfig(configFile)
		partitions := 3

		createTopic(config.Kafka.Input.Source.Topic, partitions)
		messages := []string{"aaa", "bbb", "ccc"}
		for i := 0; i < partitions; i++ {
			writeToTopic(messages[0:i+1], config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		start := time.Now()
		output, err := kafkaLoaderEndEOF(configFile)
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
				Expect(record.PartitionID == i).To(BeTrue())
				Expect(record.BeginOffset == 0).To(BeTrue())
				Expect(record.EndOffset == int64(i+1)).To(BeTrue())

				d := record.EndTime.Sub(record.StartTime)
				Expect(d < duration).To(BeTrue())
			}
		}
	})

	It("check prints latest history records, target table in user specified schema", func() {

		configFile := getConfigPath("end2end_check_schema.yml")
		config := kafkaload.ParseConfig(configFile)
		schema := config.Kafka.Output.Schema
		table := config.Kafka.Output.Table
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE SCHEMA "+schema)
		sql := fmt.Sprintf("CREATE TABLE %s(c1 TEXT);", db.GetQuotedSchemaTable(schema, table))
		testhelper.AssertQueryRuns(testdbConn.Connection(), sql)
		partitions := 3

		createTopic(config.Kafka.Input.Source.Topic, partitions)
		messages := []string{"aaa", "bbb", "ccc"}
		for i := 0; i < partitions; i++ {
			writeToTopic(messages[0:i+1], config.Kafka.Input.Source.Brokers,
				config.Kafka.Input.Source.Topic, int32(i), kafka.OffsetBeginning)
		}
		start := time.Now()
		output, err := kafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}
		duration := time.Since(start)

		output, err = kafkaCheck(configFile, "latest")
		if err != nil {
			Fail(err.Error())
		}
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
				Expect(record.PartitionID == i).To(BeTrue())
				Expect(record.BeginOffset == 0).To(BeTrue())
				Expect(record.EndOffset == int64(i+1)).To(BeTrue())

				d := record.EndTime.Sub(record.StartTime)
				Expect(d < duration).To(BeTrue())
			}
		}
	})

	It("check prints all history records", func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("end2end_check_all.yml")
		config := kafkaload.ParseConfig(configFile)
		partitions := 2
		numLines := 350 // batch size is 200

		createTopic(config.Kafka.Input.Source.Topic, partitions)
		// send message to partition 0
		messages := make([]string, numLines)
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 0, j)
		}
		writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 0, kafka.OffsetBeginning)
		//load partition 0 messages into gpdb, 2 batches
		_, err := kafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}

		// send message to partition 1
		for j := 0; j < numLines; j++ {
			messages[j] = fmt.Sprintf("%s_part:%d_line:%d", "test string", 1, j)
		}
		writeToTopic(messages, config.Kafka.Input.Source.Brokers, config.Kafka.Input.Source.Topic, 1, kafka.OffsetBeginning)
		//load partition 1 messages into gpdb, 2 batches
		_, err = kafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}

		output, err := kafkaCheck(configFile, "all")
		if err != nil {
			Fail(err.Error())
		}
		output = getKafkaLoaderLog(output)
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
	record.PartitionID, err = strconv.Atoi(columns[0])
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
