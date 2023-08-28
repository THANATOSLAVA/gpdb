package resume_test

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("Resume Jobs test", func() {
	var jobStoreDir string
	var jobStoreCnf *common.JobStoreConfig
	var gpssCmd *exec.Cmd
	var loader testutil.JobLoader
	var broker string
	var ctx context.Context
	var cancelFunc context.CancelFunc
	var baseFileConfigPath = testutil.GetTestDataPath("simple_correct_file.yml")
	var baseKafkaConfigPath = testutil.GetTestDataPath("simple_correct.yml")
	testFileRowCount := 100

	BeforeEach(func() {
		var err error
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		jobStoreDir, err = ioutil.TempDir(os.TempDir(), "resume_job_test")
		jobStoreCnf = &common.JobStoreConfig{File: &common.JobFileStoreConfig{Directory: jobStoreDir}}
		Expect(err).To(BeNil())
		gpssCmd = startGpss(ctx, jobStoreCnf, false)
		loader = &testutil.Separate{}
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_file_1;")
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_file_2;")
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_1;")
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_kafka_2;")

		jc, err := parse.OmniParseFileToJobConfig(baseKafkaConfigPath, nil)
		Expect(err).To(Succeed())
		Expect(jc.ForeignSourceKafka).ToNot(BeNil())
		broker = jc.ForeignSourceKafka.Source.Brokers
		utils.DropHistoryTables(testdb)
	})

	AfterEach(func() {
		cancelFunc()
		shutdownGpss(gpssCmd)
		_ = os.RemoveAll(jobStoreDir)
	})

	populateFileJobData := func(path string) {
		messages := make([]string, testFileRowCount)
		for i := 0; i < testFileRowCount; i++ {
			messages[i] = fmt.Sprintf("message %d", i)
		}
		testutil.WriteDataToFile(path, messages)
	}

	waitRowsInserted := func(table string, rowCount int, timeout time.Duration) error {
		start := time.Now()
		for {
			result := make([]int, 0)
			err := testdb.Select(&result, fmt.Sprintf(`SELECT COUNT(*) from %s;`, table))
			if err != nil {
				return err
			}
			if result[0] == rowCount {
				return nil
			}
			if result[0] > rowCount {
				return fmt.Errorf("more rows are inserted than expected. %d vs %d", rowCount, result[0])
			}
			end := time.Now()
			if end.Sub(start) >= timeout {
				return fmt.Errorf("timeout to wait %d rows inserted to %s ", rowCount, table)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	It("Resume an error file job", func() {
		// Submit & start a file job which will fail since the target table doesn't exist
		testhelper.AssertQueryRuns(testdb, "DROP TABLE IF EXISTS tbl_1_column_text;")
		configFile := testutil.GetTestDataPath("simple_correct_file.yml")
		jc, err := parse.OmniParseFileToJobConfig(configFile, nil)
		Expect(err).To(BeNil())
		Expect(jc.ForeignSourceFile).ToNot(BeNil())
		populateFileJobData(jc.ForeignSourceFile.Source.GetFilePath())
		flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		jf1, err := loader.Load(ctx, flag)
		Expect(err).NotTo(BeNil())
		out, err := loader.Wait(ctx)
		Expect(err).ToNot(BeNil())
		matchStr := fmt.Sprintf(` failed, .*pq: relation "%s.%s" does not exist`, jc.ForeignSourceFile.Output.Schema, jc.ForeignSourceFile.Output.Table)
		Expect(out).To(testutil.MatchPattern(jf1.GetID() + matchStr))

		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		// Restart gpss
		shutdownGpss(gpssCmd)
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		// Now the job should be re-submitted and started
		err = waitRowsInserted("tbl_1_column_text", testFileRowCount, 10*time.Second)
		Expect(err).To(BeNil())
		// The job status is STOPPED NOW
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err := testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr := string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_SUCCESS", jf1.GetID()))

		// Restart gpss
		shutdownGpss(gpssCmd)
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		// The job should not be resumed and the status should still be stopped
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err = testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr = string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_SUBMITTED", jf1.GetID()))
		// No new rows should be inserted
		err = waitRowsInserted("tbl_1_column_text", testFileRowCount, 10*time.Second)
		Expect(err).To(BeNil())
	})

	It("Resume an running kafka job", func() {
		testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
		testutil.TruncateTopic(broker, "test1", []int32{0})
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testutil.WriteToTopic([]string{"1"}, broker, "test1", 0, kafka.OffsetBeginning, true)

		// Submit & start a valid kafka job
		configFile := testutil.GetTestDataPath("simple_correct.yml")
		flag := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		_, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())
		err = waitRowsInserted("tbl_1_column_text", 1, 10*time.Second)
		Expect(err).To(BeNil())

		shutdownGpss(gpssCmd)
		time.Sleep(2 * time.Second)
		testutil.WriteToTopic([]string{"2"}, broker, "test1", 0, kafka.OffsetEnd, false)
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		err = waitRowsInserted("tbl_1_column_text", 2, 10*time.Second)
		Expect(err).To(BeNil())
		type ret struct {
			C1 string
		}
		result := make([]ret, 0)
		err = testdb.Select(&result, "SELECT * from tbl_1_column_text ORDER BY c1;")
		Expect(err).To(BeNil())
		Expect(result).To(HaveLen(2))
		Expect(result[1].C1).To(Equal("2"))
	})

	It("Remove should also remove the job from store", func() {
		testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
		testutil.TruncateTopic(broker, "test1", []int32{0})
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_1_column_text(c1 TEXT);")

		// Submit & start a valid kafka job 1
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_1(c1 TEXT);")
		kConf1, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_1")
		Expect(err).To(BeNil())
		flag := testutil.WithArgument(testutil.EmptyFlag(), kConf1)
		kf1, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())

		// it is running
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err := testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr := string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf1.GetID()))

		// Stop and remove the job
		flag = testutil.WithArgument(testutil.EmptyFlag(), kf1.GetID())
		outBytes, err = testutil.RunCliStop(ctx, flag)
		Expect(err).To(BeNil(), string(outBytes))
		outBytes, err = testutil.RunCliRemove(ctx, flag)
		Expect(err).To(BeNil(), string(outBytes))

		// Restart gpss
		shutdownGpss(gpssCmd)
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		// no jobs should be listed
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err = testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr = string(outBytes)
		Expect(outStr).ToNot(ContainSubstring(kf1.GetID()))
	})

	It("Corrupted job store should not block gpss", func() {
		testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
		testutil.TruncateTopic(broker, "test1", []int32{0})
		// Submit & start a valid kafka job 1
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_1(c1 TEXT);")
		kConf1, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_1")
		Expect(err).To(BeNil())
		flag := testutil.WithArgument(testutil.EmptyFlag(), kConf1)
		kf1, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())

		// Submit & start kafka job 2
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_2(c1 TEXT);")
		kConf2, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_2")
		Expect(err).To(Succeed())
		flag = testutil.WithArgument(testutil.EmptyFlag(), kConf2)
		kf2, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())

		// They are running
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err := testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr := string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf1.GetID()))
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf2.GetID()))

		// Stop gpss
		shutdownGpss(gpssCmd)
		testutil.WriteToTopic([]string{"1"}, broker, "test1", 0, kafka.OffsetEnd, true)
		// Corrupt the submit request proto file
		reqProtoPath := path.Join(jobStoreDir, kf1.GetID(), "config.yml")
		err = ioutil.WriteFile(reqProtoPath, []byte("GotYou"), 0644)
		Expect(err).To(BeNil())
		// Restart the gpss
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		err = waitRowsInserted("tbl_kafka_2", 1, 10*time.Second)
		Expect(err).To(BeNil())
		// They are running
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err = testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr = string(outBytes)
		// job1 was not resumed
		Expect(outStr).ToNot(ContainSubstring(kf1.GetID()))
		// job2 was resumed
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf2.GetID()))
	})

	It("Resume multi jobs", func() {
		testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
		testutil.TruncateTopic(broker, "test1", []int32{0})
		jc, err := parse.OmniParseFileToJobConfig(baseFileConfigPath, nil)
		Expect(err).To(BeNil())
		Expect(jc.ForeignSourceFile).ToNot(BeNil())
		//noinspection GoNilness
		populateFileJobData(jc.ForeignSourceFile.Source.GetFilePath())
		testutil.WriteToTopic([]string{"1"}, broker, "test1", 0, kafka.OffsetBeginning, true)

		// ForeignSourceFile job 1, fails since the table doesn't exist
		fConf1, err := testutil.ReplaceAndCreateNewFile(baseFileConfigPath, "tbl_1_column_text", "tbl_file_1")
		Expect(err).To(Succeed())
		Expect(err).To(BeNil())
		flag := testutil.WithArgument(testutil.EmptyFlag(), fConf1)
		jf1, err := loader.Load(ctx, flag)
		Expect(err).NotTo(BeNil())
		out, err := loader.Wait(ctx)
		Expect(err).ToNot(BeNil())
		matchStr := fmt.Sprintf(` failed, .*pq: relation "%s.%s" does not exist`, jc.ForeignSourceFile.Output.Schema, "tbl_file_1")
		Expect(out).To(testutil.MatchPattern(jf1.GetID() + matchStr))

		// ForeignSourceFile job 2, succeed
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_file_2(c1 TEXT);")
		fConf2, err := testutil.ReplaceAndCreateNewFile(baseFileConfigPath, "tbl_1_column_text", "tbl_file_2")
		Expect(err).To(Succeed())
		flag = testutil.WithArgument(testutil.EmptyFlag(), fConf2)
		jf2, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())
		out, err = loader.Wait(ctx)
		Expect(err).To(BeNil(), strings.Join(out, "\n"))
		err = waitRowsInserted("tbl_file_2", testFileRowCount, 0)
		Expect(err).To(BeNil())

		// Submit & start a valid kafka job 1
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_1(c1 TEXT);")
		kConf1, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_1")
		Expect(err).To(BeNil())
		flag = testutil.WithArgument(testutil.EmptyFlag(), kConf1)
		kf1, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())
		err = waitRowsInserted("tbl_kafka_1", 1, 10*time.Second)
		Expect(err).To(BeNil())

		// Submit an error kafka job 2
		kConf2, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_2")
		Expect(err).To(BeNil())
		flag = testutil.WithArgument(testutil.EmptyFlag(), kConf2)
		kf2, err := loader.Load(ctx, flag)
		Expect(err).NotTo(BeNil())
		out, err = loader.Wait(ctx)
		Expect(err).ToNot(BeNil())
		matchStr = fmt.Sprintf(` failed, .*pq: relation "%s.%s" does not exist`, jc.ForeignSourceFile.Output.Schema, "tbl_kafka_2")
		Expect(out).To(testutil.MatchPattern(kf2.GetID() + matchStr))

		shutdownGpss(gpssCmd)
		time.Sleep(3 * time.Second)
		// Create the missing tables, so the failed job can be resumed
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_file_1(c1 TEXT);")
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_2(c1 TEXT);")
		gpssCmd = startGpss(ctx, jobStoreCnf, false)

		// The jobs should be resumed. Stopped jobs should not be restarted
		err = waitRowsInserted("tbl_kafka_1", 1, 10*time.Second)
		Expect(err).To(BeNil())
		err = waitRowsInserted("tbl_kafka_2", 1, 10*time.Second)
		Expect(err).To(BeNil())
		err = waitRowsInserted("tbl_file_1", testFileRowCount, 10*time.Second)
		Expect(err).To(BeNil())
		err = waitRowsInserted("tbl_file_2", testFileRowCount, 10*time.Second)
		Expect(err).To(BeNil())

		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err := testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr := string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_SUCCESS", jf1.GetID()))
		Expect(outStr).To(MatchRegexp("%s.*JOB_SUBMITTED", jf2.GetID()))
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf1.GetID()))
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf2.GetID()))
	})

	It("--clear-job-store", func() {
		testutil.CreateTopic("test1", 1, "127.0.0.1:9092")
		testutil.TruncateTopic(broker, "test1", []int32{0})

		// Submit & start a valid kafka job 1
		testhelper.AssertQueryRuns(testdb, "CREATE TABLE tbl_kafka_1(c1 TEXT);")
		kConf1, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_1")
		Expect(err).To(BeNil())
		flag := testutil.WithArgument(testutil.EmptyFlag(), kConf1)
		kf1, err := loader.Load(ctx, flag)
		Expect(err).To(BeNil())

		// Submit & start kafka job 2, fails since the target table doesn't exist
		kConf2, err := testutil.ReplaceAndCreateNewFile(baseKafkaConfigPath, "tbl_1_column_text", "tbl_kafka_2")
		Expect(err).To(Succeed())
		flag = testutil.WithArgument(testutil.EmptyFlag(), kConf2)
		kf2, err := loader.Load(ctx, flag)
		Expect(err).NotTo(BeNil())
		out, err := loader.Wait(ctx)
		Expect(err).ToNot(BeNil())
		matchStr := fmt.Sprintf(` failed, .*pq: relation "%s.%s" does not exist`, "public", "tbl_kafka_2")
		Expect(out).To(testutil.MatchPattern(kf2.GetID() + matchStr))

		// Check their status
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err := testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr := string(outBytes)
		Expect(outStr).To(MatchRegexp("%s.*JOB_RUNNING", kf1.GetID()))
		Expect(outStr).To(MatchRegexp("%s.*JOB_ERROR", kf2.GetID()))

		// restart gpss with '--clear-job-store'
		shutdownGpss(gpssCmd)
		time.Sleep(3 * time.Second)
		gpssCmd = startGpss(ctx, jobStoreCnf, true)

		// The both jobs should not exist
		flag = testutil.WithArgument(testutil.EmptyFlag(), "--all")
		outBytes, err = testutil.RunCliList(ctx, flag)
		Expect(err).To(BeNil())
		outStr = string(outBytes)
		Expect(outStr).ToNot(ContainSubstring(kf1.GetID()))
		Expect(outStr).ToNot(ContainSubstring(kf2.GetID()))
	})
})
