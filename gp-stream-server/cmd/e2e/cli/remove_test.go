package cli_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pivotal/gp-stream-server/common"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	utils "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/manager"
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
		Expect(err).NotTo(BeNil(), string(got))
		Expect(string(got)).To(ContainSubstring(manager.ErrJobNotFound.Error()))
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
		Expect(err).To(BeNil(), string(got))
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

		Expect(err).NotTo(BeNil(), string(got))

		// check notexist job
		Expect(string(got)).To(ContainSubstring(manager.ErrJobNotFound.Error()))

		// check job1, still running
		Expect(string(got)).To(ContainSubstring(manager.ErrJobIsRunning.Error()))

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
		Expect(err).NotTo(BeNil(), string(got))

		// check job1, still running

		Expect(string(got)).To(ContainSubstring(manager.ErrJobIsRunning.Error()))

		// check job2, removed
		Expect(string(got)).Should(MatchRegexp(regexFormat, job2, "success", ""))

		Expect(countLines(string(got))).To(Equal(2))
	})

	It("remove one job with authentication enabled", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()

		// start gpss with auth enabled config file
		testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
		serverConfigFile := testutil.GetTestDataPath("gpss_cli_test_auth.json")
		var flag = testutil.EmptyFlag()
		testutil.WithConfig(flag, serverConfigFile)
		sconfig, err := common.GetConfig(serverConfigFile)
		if err != nil {
			Fail(err.Error())
		}
		gpssCommand, err = testutil.StartGpssServerWithConfigNoOutput(cliCtx, sconfig)
		Expect(err).To(BeNil())

		//stop and remove job1 which is still in running
		job1 := NewJobName()
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)

		utils.KafkaWriteMessages([]string{"test"}, config)

		// job1
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, job1)
		flags = testutil.WithUserName(flags, "cliAuth")
		flags = testutil.WithPassword(flags, "666")
		_, err = testutil.RunCliSubmit(cliCtx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		flags = testutil.WithUserName(flags, "cliAuth")
		flags = testutil.WithPassword(flags, "666")
		_, err = testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil())
		_, err = testutil.RunCliStop(cliCtx, flags)
		Expect(err).To(BeNil())

		// remove job
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		flags = testutil.WithUserName(flags, "cliAuth")
		flags = testutil.WithPassword(flags, "666")
		got, err := testutil.RunCliRemove(cliCtx, flags)
		Expect(err).To(BeNil())

		// check job1, removed
		Expect(string(got)).Should(MatchRegexp(regexFormat, job1, "success", ""))

		// need to stop auth enabled gpss
		testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
		gpssCommand, _, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
		Expect(err).To(BeNil())

	})

	It("remove all jobs, no jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		flags := testutil.WithAll(testutil.EmptyFlag())
		got, err := testutil.RunCliRemove(cliCtx, flags)
		Expect(err).To(BeNil())
		Expect(countLines(string(got))).To(Equal(0))
	})

	It("force remove one running job", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()

		// start job1
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)
		utils.KafkaWriteMessages([]string{"test"}, config)

		job1 := NewJobName()
		flags := testutil.WithArgument(testutil.EmptyFlag(), configFile)
		flags = testutil.WithJobName(flags, job1)
		_, err := testutil.RunCliSubmit(cliCtx, flags)
		Expect(err).To(BeNil())
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		_, err = testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil())

		//force remove job1 which is still in running
		flags = testutil.WithArgument(testutil.EmptyFlag(), job1)
		flags = testutil.WithForce(flags)
		got, err := testutil.RunCliRemove(cliCtx, flags)

		// check job1, removed success
		Expect(err).To(BeNil())
		Expect(string(got)).Should(MatchRegexp(regexFormat, job1, "success", ""))
	})

	It("force remove multiple running jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)
		utils.KafkaWriteMessages([]string{"test"}, config)
		jobID1 := "job1"
		jobID2 := "job2"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		// submit job2
		configFile2 := testutil.GetTestDataPath("simple_correct_2.yml")
		submitJob(cliCtx, configFile2, jobID2)

		// start job1 and job2
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil(), string(got))

		flags1 := testutil.WithArgument(testutil.EmptyFlag(), jobID2)
		flags1 = testutil.WithForceResetLatest(flags1)
		got, err = testutil.RunCliStart(cliCtx, flags1)
		Expect(err).To(BeNil(), string(got))

		//force remove jobs which are still in running
		flags = testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithArgument(flags, jobID2)
		flags = testutil.WithForce(flags)
		got, err = testutil.RunCliRemove(cliCtx, flags)
		Expect(err).To(BeNil())
		// check job1, removed success
		Expect(string(got)).Should(MatchRegexp(regexFormat, jobID1, "success", ""))
		// check job2, removed success
		Expect(string(got)).Should(MatchRegexp(regexFormat, jobID2, "success", ""))
		Expect(countLines(string(got))).To(Equal(2))
	})

	It("force remove all the running jobs", func() {
		cliCtx, canl := context.WithTimeout(context.Background(), time.Minute)
		defer canl()
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")
		config := utils.ParseConfigForTest(configFile)
		utils.KafkaWriteMessages([]string{"test"}, config)
		jobID1 := "job1"
		jobID2 := "job2"
		// submit job1
		submitJob(cliCtx, configFile, jobID1)
		// submit job2
		configFile2 := testutil.GetTestDataPath("simple_correct_2.yml")
		submitJob(cliCtx, configFile2, jobID2)

		// start job1 and job2
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobID1)
		flags = testutil.WithForceResetLatest(flags)
		got, err := testutil.RunCliStart(cliCtx, flags)
		Expect(err).To(BeNil(), string(got))

		flags1 := testutil.WithArgument(testutil.EmptyFlag(), jobID2)
		flags1 = testutil.WithForceResetLatest(flags1)
		got, err = testutil.RunCliStart(cliCtx, flags1)
		Expect(err).To(BeNil(), string(got))

		//force remove all the jobs with --all
		flags = testutil.WithAll(testutil.EmptyFlag())
		flags = testutil.WithForce(flags)
		got, err = testutil.RunCliRemove(cliCtx, flags)
		Expect(err).To(BeNil())
		// check job1, removed success
		Expect(string(got)).Should(MatchRegexp(regexFormat, jobID1, "success", ""))
		// check job2, removed success
		Expect(string(got)).Should(MatchRegexp(regexFormat, jobID2, "success", ""))
		Expect(countLines(string(got))).To(Equal(2))
	})
})
