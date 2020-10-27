package command_start_all

import (
	"context"
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/server/job"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func fetchJobId(message string) string {
	reg := regexp.MustCompile("JobID: ([0-9a-fA-F]*)")
	if index := reg.FindStringIndex(message); index != nil {
		return message[index[0]+len(cmd.MessageJobIDPrefix) : index[1]]
	}
	return ""
}

var _ = Describe("gpsscli start job tests with --all option", func() {
	var ctx context.Context
	var cancelFunc context.CancelFunc

	BeforeEach(func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_start_all_1_column_text;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_start_all_2_column_text;")
		testutil.DropKafkaHistoryTables(testDB)
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_start_all_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_start_all_2_column_text(c1 TEXT);")
	})

	AfterEach(func() {
		cancelFunc()
	})

	submitJob := func(configFile string) string {
		output, err := testutil.RunCliSubmit(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), configFile))
		Expect(err).To(BeNil())

		return fetchJobId(string(output))
	}

	startAllJobs := func(quitAtEOF bool) string {
		preFlag := testutil.EmptyFlag()
		if quitAtEOF {
			preFlag = testutil.WithQeof(preFlag)
		}
		preFlag = testutil.WithAll(preFlag)
		output, err := testutil.RunCliStart(ctx, preFlag)
		Expect(err).To(BeNil())
		return string(output)
	}

	stopJob := func(jobId string) string {
		output, err := testutil.RunCliStop(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), jobId))
		Expect(err).To(BeNil())
		return string(output)
	}

	removeJob := func(jobId string) string {
		output, err := testutil.RunCliRemove(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), jobId))
		Expect(err).To(BeNil())
		return string(output)
	}

	waitStatus := func(jobId string, status string, timeout int) bool {
		statusChanged := false
		for i := 0; i < timeout; i++ {
			output, err := testutil.RunCliStatus(ctx,
				testutil.WithArgument(testutil.EmptyFlag(), jobId))
			if err != nil {
				gpss.Glogger.Debugf("kafka get status failed: %v", err)
				break
			}
			if strings.Contains(string(output), status) {
				statusChanged = true
				break
			}
			time.Sleep(1 * time.Second)
		}
		return statusChanged
	}

	It("gpsscli start jobs with --all option", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_test_start_all_1.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())

		job1Source := job1Config.Kafka.Source
		testutil.WriteToTopic([]string{"1"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_test_start_all_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())

		job2Source := job2Config.Kafka.Source
		testutil.WriteToTopic([]string{"2"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		job1Id := submitJob(job1ConfigFile)
		job2Id := submitJob(job2ConfigFile)

		output := startAllJobs(false)
		Expect(output).To(ContainSubstring("all Jobs are started"))

		stopJob(job1Id)
		stopJob(job2Id)

		removeJob(job1Id)
		removeJob(job2Id)
	})

	It("gpsscli start jobs with --all and --quit-at-eof option", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_test_start_all_1.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())

		job1Source := job1Config.Kafka.Source
		testutil.WriteToTopic([]string{"1", "2"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_test_start_all_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())

		job2Source := job2Config.Kafka.Source
		testutil.WriteToTopic([]string{"3", "4", "5"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		job1Id := submitJob(job1ConfigFile)
		job2Id := submitJob(job2ConfigFile)

		output := startAllJobs(true)
		Expect(output).To(ContainSubstring("all Jobs are started"))

		statusChanged := waitStatus(job1Id, job.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())

		statusChanged = waitStatus(job2Id, job.JobStoppedMsg, 10)
		Expect(statusChanged).To(BeTrue())

		result := make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_start_all_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result).To(Equal([]string{"1", "2"}))

		result = make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_start_all_2_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(3))
		Expect(result).To(Equal([]string{"3", "4", "5"}))
	})
})
