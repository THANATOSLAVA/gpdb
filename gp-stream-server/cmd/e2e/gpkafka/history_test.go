package gpkafka_test

import (
	"context"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpkafka history", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		tutil.DropHistoryTables(testdbConn)
		testhelper.AssertQueryRuns(testdbConn, "DROP SCHEMA IF EXISTS test_schema CASCADE;")
	})

	It("prints empty message if history table doesn't exist", func() {
		configFile := getConfigPath("simple_correct.yml")
		output, err := gpkafkaHistory(configFile, "latest")
		if err != nil {
			Fail(err.Error())
		}
		Expect(output).To(ContainSubstring(cmd.MessageHistoryEmpty))
	})

	It("database config wrong port ", func() {
		ctx, canl := context.WithTimeout(suiteCtx, 5*time.Minute)
		defer canl()
		configFile := getConfigPath("invalid_db_port.yml")
		var flag = testutil.EmptyFlag()
		flag = testutil.WithArgument(flag, configFile)
		flag = testutil.WithShowCommitHistory(flag, cmd.HistoryModeLatest)
		output, err := testutil.RunGpkafkaHistory(ctx, flag)
		Expect(err).NotTo(BeNil())
		Expect(string(output)).To(ContainSubstring(testutil.InvalidConfigReponse))
	})

	It("prints latest history records", func() {
		testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("simple_correct_3_parts.yml")
		config := tutil.ParseConfigForTest(configFile)
		source := &config.Kafka.Source
		tutil.TruncateTopic(source.Brokers, source.Topic, partitions)
		messages := []string{"aaa", "bbb", "ccc"}
		for i := 0; i < len(partitions); i++ {
			tutil.WriteToTopic(messages[0:i+1], source.Brokers,
				source.Topic, int32(i), kafka.OffsetBeginning)
		}
		start := time.Now()
		output, err := gpkafkaLoaderEndEOF(configFile)
		if err != nil {
			Fail(err.Error())
		}
		duration := time.Since(start)
		//WaitGpssPortFree()
		// there is no need to call the func, because gpss server haven't started at all
		output, err = gpkafkaHistory(configFile, "latest")
		if err != nil {
			Fail(err.Error())
		}
		gplog.Debug("check results \n %v", output)
		Expect(output).To(ContainSubstring(cmd.MessageHistoryHeader))
		lines := strings.Split(output, "\n")
		if len(lines) < len(partitions)+1 {
			Fail("invalid table output")
		} else {
			for i := 0; i < len(partitions); i++ {
				record, err := tutil.ParseHistoryRecord(lines[i+1])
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

	It("prints all history records", func() {
		testhelper.AssertQueryRuns(testdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		configFile := getConfigPath("end2end_check_all.yml")
		config := tutil.ParseConfigForTest(configFile)
		batchSize := config.Kafka.Commit.MaxRow
		if 0 == batchSize {
			Fail("batch shoud not be zero, check the config file: \n" + configFile)
		}
		source := &config.Kafka.Source
		tutil.TruncateTopic(source.Brokers, source.Topic, partitions)
		numLines := 350
		batchs := len(partitions) * (numLines/int(batchSize) + 1) // the batch numbers should be
		for _, partition := range partitions {
			messages := genMessages(int(partition), numLines)
			tutil.WriteToTopic(messages, config.Kafka.Source.Brokers, config.Kafka.Source.Topic, partition, kafka.OffsetBeginning)
			_, err := gpkafkaLoaderEndEOF(configFile)
			if err != nil {
				Fail(err.Error())
			}
		}

		output, err := gpkafkaHistory(configFile, "all")
		if err != nil {
			Fail(err.Error())
		}
		gplog.Debug("check results \n %v", output)
		lines := strings.Split(output, "\n")
		Expect(output).To(ContainSubstring(cmd.MessageHistoryHeader))
		// remove potential empty lines
		var emptyLines int
		for _, line := range lines {
			if "" == line {
				emptyLines++
			}
		}
		Expect(lines).To(HaveLen(batchs + 1 + emptyLines)) // batchs + header(1) + empty lines
	})
})
