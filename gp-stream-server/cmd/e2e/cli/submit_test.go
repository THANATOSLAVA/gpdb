package cli_test

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpsscli submit job tests", func() {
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

	submitJob := func(configFiles ...string) string {
		cmdFlags := testutil.EmptyFlag()
		for _, configFile := range configFiles {
			cmdFlags = testutil.WithArgument(cmdFlags, configFile)
		}

		output, err := testutil.RunCliSubmit(ctx, cmdFlags)
		Expect(err).To(BeNil())

		return string(output)
	}

	listJobStatus := func(jobName string) string {
		output, err := testutil.RunCliStatus(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), jobName))
		Expect(err).To(BeNil())

		return string(output)
	}

	removeJob := func(jobId string) string {
		output, err := testutil.RunCliRemove(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), jobId))
		Expect(err).To(BeNil())
		return string(output)
	}

	It("gpsscli submit multiple jobs", func() {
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
		_ = submitJob(job1ConfigFile, job2ConfigFile)

		o := listJobStatus("simple_correct_1")
		Expect(o).To(ContainSubstring("Job simple_correct_1, status JOB_SUBMITTED"))

		o = listJobStatus("simple_correct_2")
		Expect(o).To(ContainSubstring("Job simple_correct_2, status JOB_SUBMITTED"))

		removeJob("simple_correct_1")
		removeJob("simple_correct_2")
	})
})
