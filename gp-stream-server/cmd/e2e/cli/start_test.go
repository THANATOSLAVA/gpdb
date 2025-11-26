package cli_test

import (
	"context"
	"github.com/pivotal/gp-stream-server/cmd/cli"
	"regexp"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func fetchJobId(message string) string {
	reg := regexp.MustCompile("JobID: ([0-9a-fA-F]*)")
	if index := reg.FindStringIndex(message); index != nil {
		return message[index[0]+len(cli.MessageJobIDPrefix) : index[1]]
	}
	return ""
}

var _ = Describe("gpsscli start job tests with --all option", func() {
	var ctx context.Context
	var cancelFunc context.CancelFunc

	BeforeEach(func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 1*time.Minute)
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_column_text;")
		testutil.DropKafkaHistoryTables(testDB)
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_2_column_text(c1 TEXT);")
	})

	AfterEach(func() {
		cancelFunc()
	})

	startAllJobs := func() string {
		preFlag := testutil.EmptyFlag()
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

	It("gpsscli start jobs with --all option", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())

		job1Source := job1Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"1"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())

		job2Source := job2Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"2"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		job1Id := submitJob(ctx, job1ConfigFile, "")
		job2Id := submitJob(ctx, job2ConfigFile, "")

		output := startAllJobs()
		Expect(output).To(ContainSubstring("all Jobs are started"))

		stopJob(job1Id)
		stopJob(job2Id)

		removeJob(ctx, job1Id)
		removeJob(ctx, job2Id)
	})
})
