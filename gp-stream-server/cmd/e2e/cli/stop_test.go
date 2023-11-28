package cli_test

import (
	"context"
	"fmt"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	tutil "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/parse"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
)

var _ = Describe("gpsscli stop job tests", func() {
	BeforeEach(func() {
		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_text;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_2_text(k text, v text);")
		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_3_text;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_3_text(k text, v text, t text);")
		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 text);")
		testutil.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_column_text;")
		testutil.AssertQueryRuns(testDB, "CREATE TABLE tbl_2_column_text(c1 text);")
		tutil.DropHistoryTables(testDB)
	})

	It("gpsscli stop all jobs successfully", func() {
		numPartitions := 3
		// lines per partition
		numLines := 1000
		// job1 loads partition 0 and 1 of topic test3
		configFile := testutil.GetTestDataPath("end2end_kafka_partial_load_range_kv.yml")
		config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
		source := &config.ForeignSourceKafka.Source
		// get partition offset
		var test3Offset [3]int64
		test3Offset[0] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 0)
		test3Offset[1] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 1)
		test3Offset[2] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 2)

		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		jobID1 := "partialLoad1"
		jobID2 := "partialLoad2"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		defer removeJob(cliCtx, jobID1)
		// job2 loads partition 2 of topic test3
		configFile2 := testutil.GetTestDataPath("end2end_kafka_partial_load_single_kvt.yml")
		// submit job2
		submitJob(cliCtx, configFile2, jobID2)
		defer removeJob(cliCtx, jobID2)
		// start job1 and job2 with --force-reset-latest, so no need to truncate topic
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil(), string(got))

		flags1 := testutil.WithArgument(testutil.EmptyFlag(), jobID2)
		flags1 = testutil.WithForceResetLatest(flags1)
		got, err = testutil.RunCliStart(cliCtx, flags1)
		Expect(err).To(BeNil(), string(got))

		// write data to all partitions
		for part := 0; part < numPartitions; part++ {
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}
		// wait for job done
		serverAddr := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 0, test3Offset[0]+int64(numLines), serverAddr)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 1, test3Offset[1]+int64(numLines), serverAddr)
		tutil.WaitForKafkaPartitionEOFByServer(jobID2, 2, test3Offset[2]+int64(numLines), serverAddr)
		// stop job1 and job2
		flags = testutil.WithAll(testutil.EmptyFlag())
		got, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).To(BeNil())
		Expect(string(got)).To(MatchRegexp("stop the following jobs successfully: .*%s.*", jobID1))
		Expect(string(got)).To(MatchRegexp("stop the following jobs successfully: .*%s.*", jobID2))

		_, _ = testutil.RunCliWait(cliCtx, testutil.WithArgument(flags, jobID1))
		_, _ = testutil.RunCliWait(cliCtx, testutil.WithArgument(flags, jobID2))
		// check result
		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT count(*) from tbl_2_text;")
		Expect(result[0]).To(Equal(numLines * 2))
		result = result[:0]
		_ = testDB.Select(&result, "SELECT count(*) from tbl_3_text;")
		Expect(result[0]).To(Equal(numLines * 1))
	})

	It("gpsscli stop scheduled jobs successfully", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_inf_2.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())

		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()

		job1Source := job1Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"1"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_scheduled_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())

		job2Source := job2Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"2"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		jobID1 := "infinitelyRun"
		jobID2 := "scheduledRun"
		submitJob(cliCtx, job1ConfigFile, jobID1)
		defer removeJob(cliCtx, jobID1)
		submitJob(cliCtx, job2ConfigFile, jobID2)
		defer removeJob(cliCtx, jobID2)

		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil(), string(got))

		flags1 := testutil.WithArgument(testutil.EmptyFlag(), jobID2)
		flags1 = testutil.WithForceResetLatest(flags1)
		got, err = testutil.RunCliStart(cliCtx, flags1)
		Expect(err).To(BeNil(), string(got))

		cmdarg := testutil.WithArgument(testutil.EmptyFlag(), "--all")
		got, err = testutil.RunCliList(context.Background(), cmdarg)
		Expect(err).To(BeNil(), string(got))
		Expect(string(got)).To(MatchRegexp(jobID1 + ".*JOB_RUNNING"))
		Expect(string(got)).To(MatchRegexp(jobID2 + ".*JOB_RUNNING"))

		flags = testutil.WithAll(testutil.EmptyFlag())
		_, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).To(BeNil())
		time.Sleep(time.Second * 5)
		cmdarg = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		got, err = testutil.RunCliList(context.Background(), cmdarg)
		Expect(err).To(BeNil(), string(got))
		Expect(string(got)).To(MatchRegexp(jobID1 + ".*JOB_STOPPED"))
		Expect(string(got)).To(MatchRegexp(jobID2 + ".*JOB_STOPPED"))
	})

	It("gpsscli stop all jobs, some job fail", func() {
		numPartitions := 3
		// lines per partition
		numLines := 1000
		// job1 loads partition 0 and 1 of topic test3
		configFile := testutil.GetTestDataPath("end2end_kafka_partial_load_single_kvt.yml")
		config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
		source := &config.ForeignSourceKafka.Source
		// get partition offset
		test3Offset := tutil.GetPartitionOffset(source.Brokers, source.Topic, 2)

		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		jobID1 := "test3_part2"
		jobID2 := "test3_part_invalid"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		defer removeJob(cliCtx, jobID1)
		// job2 loads invalid partition of topic test3, it will fail
		configFile2 := testutil.GetTestDataPath("end2end_kafka_partial_load_range_invalid_kv.yml")
		// submit job2
		submitJob(cliCtx, configFile2, jobID2)
		defer removeJob(cliCtx, jobID2)
		// start job1 and job2 with --force-reset-latest, so no need to truncate topic

		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil(), string(got))

		flags1 := testutil.WithArgument(testutil.EmptyFlag(), jobID2)
		flags1 = testutil.WithForceResetLatest(flags1)
		got, err = testutil.RunCliStart(cliCtx, flags1)
		Expect(err).NotTo(BeNil(), string(got))

		// write data to all partitions
		for part := 0; part < numPartitions; part++ {
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}
		// wait for job done
		serverAddr := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 2, test3Offset+int64(numLines), serverAddr)
		// stop job1 and job2
		flags = testutil.WithAll(testutil.EmptyFlag())
		got, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).NotTo(BeNil(), string(got))
		Expect(string(got)).To(MatchRegexp("stop the following jobs successfully: .*%s.*", jobID1))
		Expect(string(got)).To(MatchRegexp("stop the following jobs failed: .*%s.*", jobID2))

		// check result
		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT count(*) from tbl_3_text;")
		Expect(result[0]).To(Equal(numLines * 1))
	})
	It("gpsscli start/stop multiple jobs", func() {
		numPartitions := 3
		// lines per partition
		numLines := 1000
		// job1 loads partition 0 and 1 of topic test3
		configFile := testutil.GetTestDataPath("end2end_kafka_partial_load_range_kv.yml")
		config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
		source := &config.ForeignSourceKafka.Source
		// get partition offset
		var test3Offset [3]int64
		test3Offset[0] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 0)
		test3Offset[1] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 1)
		test3Offset[2] = tutil.GetPartitionOffset(source.Brokers, source.Topic, 2)

		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		jobID1 := "partialLoad1"
		jobID2 := "partialLoad2"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		defer removeJob(cliCtx, jobID1)
		// job2 loads partition 2 of topic test3
		configFile2 := testutil.GetTestDataPath("end2end_kafka_partial_load_single_kvt.yml")
		// submit job2
		submitJob(cliCtx, configFile2, jobID2)
		defer removeJob(cliCtx, jobID2)
		// start job1 and job2 with --force-reset-latest, so no need to truncate topic
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithArgument(flags, jobID2)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil())
		Expect(string(got)).To(MatchRegexp("Job %s is started", jobID1))
		Expect(string(got)).To(MatchRegexp("Job %s is started", jobID2))
		// write data to all partitions
		for part := 0; part < numPartitions; part++ {
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}
		// wait for job done
		serverAddr := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 0, test3Offset[0]+int64(numLines), serverAddr)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 1, test3Offset[1]+int64(numLines), serverAddr)
		tutil.WaitForKafkaPartitionEOFByServer(jobID2, 2, test3Offset[2]+int64(numLines), serverAddr)
		// stop job1 and job2
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithArgument(flags, jobID2)
		got, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).To(BeNil())
		Expect(string(got)).To(MatchRegexp("stop job: %s success", jobID1))
		Expect(string(got)).To(MatchRegexp("stop job: %s success", jobID2))

		// check result
		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT count(*) from tbl_2_text;")
		Expect(result[0]).To(Equal(numLines * 2))
		result = result[:0]
		_ = testDB.Select(&result, "SELECT count(*) from tbl_3_text;")
		Expect(result[0]).To(Equal(numLines * 1))
	})
	It("gpsscli start/stop multiple jobs, some jobs fail", func() {
		numPartitions := 3
		// lines per partition
		numLines := 1000
		// job1 loads partition 0 and 1 of topic test3
		configFile := testutil.GetTestDataPath("end2end_kafka_partial_load_single_kvt.yml")
		config, _ := parse.OmniParseFileToJobConfig(configFile, nil)
		source := &config.ForeignSourceKafka.Source
		// get partition offset
		test3Offset := tutil.GetPartitionOffset(source.Brokers, source.Topic, 2)

		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		jobID1 := "test3_part2"
		jobID2 := "test3_part_invalid"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		defer removeJob(cliCtx, jobID1)
		// job2 loads invalid partition of topic test3, it will fail
		configFile2 := testutil.GetTestDataPath("end2end_kafka_partial_load_range_invalid_kv.yml")
		// submit job2
		submitJob(cliCtx, configFile2, jobID2)
		defer removeJob(cliCtx, jobID2)
		// start job1 and job2 with --force-reset-latest, so no need to truncate topic
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithArgument(flags, jobID2)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("Job %s is started", jobID1))
		Expect(string(got)).To(MatchRegexp("start job: %s failed", jobID2))
		// write data to all partitions
		for part := 0; part < numPartitions; part++ {
			messages := make([]string, numLines)
			for i := 0; i < numLines; i++ {
				messages[i] = fmt.Sprintf(`{"data": "value%d"}`, i)
			}
			testutil.WriteToTopic(messages, source.Brokers, source.Topic,
				int32(part), kafka.OffsetBeginning, false)
		}
		// wait for job done
		serverAddr := fmt.Sprintf("%s:%d", "127.0.0.1", 5000)
		tutil.WaitForKafkaPartitionEOFByServer(jobID1, 2, test3Offset+int64(numLines), serverAddr)
		// stop job1 and stopped job2
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithArgument(flags, jobID2)
		got, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("stop job: %s success", jobID1))
		Expect(string(got)).To(MatchRegexp("stop job: %s failed", jobID2))

		// check result
		result := make([]int, 0)
		_ = testDB.Select(&result, "SELECT count(*) from tbl_3_text;")
		Expect(result[0]).To(Equal(numLines * 1))
	})
})
