package cli_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var (
	format      string = `%-36s%-36s%-8s%s`
	regexFormat string = `%-36s[a-z0-9 ]+%-8s%s`
)

func countLines(got string) int {
	res := strings.Split(got, "\n")
	start := false
	count := 0
	for _, line := range res {

		if start && line != "" {
			count++
		} else if line == fmt.Sprintf(format, "JobName", "JobID", "Result", "Reason") {
			start = true
		}
	}
	return count
}

func stopAndRemoveJob(cliCtx context.Context, job string) {
	flags := testutil.WithArgument(testutil.EmptyFlag(), job)
	_, err := testutil.RunCliStop(cliCtx, flags)

	Expect(err).To(BeNil())
	flags = testutil.WithArgument(testutil.EmptyFlag(), job)
	_, err = testutil.RunCliRemove(cliCtx, flags)
	Expect(err).To(BeNil())
}

var _ = Describe("gpkafka end to end integration tests", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_column_text;")
		testutil.DropKafkaHistoryTables(testDB)
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_2_column_text(c1 TEXT);")
	})

	It("job doesn't exist", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		flags := testutil.WithArgument(testutil.EmptyFlag(), "noexist")
		got, err := testutil.RunCliRemove(cliCtx, flags)
		// job not exist, so exit code is 2
		Expect(err).NotTo(BeNil())
		Expect(string(got)).To(MatchRegexp("Job can not be found"))
	})

	It("job exist, stop and remove", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)

		utils.KafkaWriteMessages([]string{"test"}, config)

		jobName := NewJobName()
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, jobName)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithShow(flags)
		_, err := testutil.RunCliLoad(cliCtx, flags)
		Expect(err).To(BeNil())

		flags = testutil.WithArgument(testutil.EmptyFlag(), jobName)
		got, err := testutil.RunCliRemove(cliCtx, flags)
		gplog.Info(string(got))
		Expect(err).To(BeNil())
		Expect(string(got)).To(MatchRegexp("success"))
	})

	It("job exist, remove multiple jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		//stop and remove job1 which is still in running
		job1 := NewJobName()
		defer stopAndRemoveJob(cliCtx, job1)

		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)

		utils.KafkaWriteMessages([]string{"test"}, config)

		// job1
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, job1)
		_, err := testutil.RunCliSubmit(cliCtx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		_, err = testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil())

		// job2
		configFile2 := testutil.GetTestDataPath("simple_correct_2.yml")
		job2 := NewJobName()
		flags = testutil.WithArgument(testutil.EmptyFlag(), configFile2)
		flags = testutil.WithJobName(flags, job2)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithShow(flags)
		_, err = testutil.RunCliLoad(cliCtx, flags)
		Expect(err).To(BeNil())

		// remove 3 jobs
		flags = testutil.WithArgument(testutil.EmptyFlag(), "notexist")
		flags = testutil.WithArgument(flags, job1)
		flags = testutil.WithArgument(flags, job2)
		got, err := testutil.RunCliRemove(cliCtx, flags)
		gplog.Info(string(got))
		Expect(err).NotTo(BeNil())

		// check notexist job
		Expect(string(got)).Should(MatchRegexp(fmt.Sprintf(format, "", "notexist", "failed", "Job can not be found")))

		// check job1, still running

		Expect(string(got)).Should(MatchRegexp(regexFormat, job1, "failed", "Job is still running"))

		// check job2, removed
		Expect(string(got)).Should(MatchRegexp(regexFormat, job2, "success", ""))
	})

	It("remove all jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		//stop and remove job1 which is still in running
		job1 := NewJobName()
		defer stopAndRemoveJob(cliCtx, job1)

		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)

		utils.KafkaWriteMessages([]string{"test"}, config)

		// job1
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, job1)
		_, err := testutil.RunCliSubmit(cliCtx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		_, err = testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil())

		// job2
		configFile2 := testutil.GetTestDataPath("simple_correct_2.yml")
		job2 := NewJobName()
		flags = testutil.WithArgument(testutil.EmptyFlag(), configFile2)
		flags = testutil.WithJobName(flags, job2)
		flags = testutil.WithQeof(flags)
		flags = testutil.WithShow(flags)
		_, err = testutil.RunCliLoad(cliCtx, flags)
		Expect(err).To(BeNil())

		// remove all jobs
		flags = testutil.WithAll(testutil.EmptyFlag())
		got, err := testutil.RunCliRemove(cliCtx, flags)
		gplog.Info(string(got))
		Expect(err).NotTo(BeNil())

		// check job1, still running

		Expect(string(got)).Should(MatchRegexp(regexFormat, job1, "failed", "Job is still running"))

		// check job2, removed
		Expect(string(got)).Should(MatchRegexp(regexFormat, job2, "success", ""))

		Expect(countLines(string(got))).To(Equal(2))
	})

	It("remove all jobs, no jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		flags := testutil.WithAll(testutil.EmptyFlag())
		got, err := testutil.RunCliRemove(cliCtx, flags)
		Expect(err).To(BeNil())
		Expect(countLines(string(got))).To(Equal(0))
	})
})
