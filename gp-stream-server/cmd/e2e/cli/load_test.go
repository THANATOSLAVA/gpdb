package cli_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/pivotal/gp-stream-server/common"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpsscli load job tests", func() {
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
		stopAllJobs(ctx)
		removeAllJobs(ctx)
		cancelFunc()
	})

	loadJobs := func(cliFlags testutil.Flager, configFiles ...string) (string, error) {
		cmdFlags := testutil.EmptyFlag()
		for _, configFile := range configFiles {
			cmdFlags = testutil.WithArgument(cmdFlags, configFile)
		}
		cmdFlags = testutil.WithQeof(cmdFlags)
		cmdFlags = testutil.WithPartition(cmdFlags)
		cmdFlags = testutil.WithShow(cmdFlags)
		if cliFlags != nil {
			cmdFlags = testutil.CombineFlagers(cmdFlags, cliFlags)
		}

		output, err := testutil.RunCliLoad(ctx, cmdFlags)
		return string(output), err
	}

	loadJobsWithProperties := func(cliFlags testutil.Flager, configFile string, properties ...string) (string, error) {
		cmdFlags := testutil.EmptyFlag()
		cmdFlags = testutil.WithArgument(cmdFlags, configFile)
		cmdFlags = testutil.WithQeof(cmdFlags)
		cmdFlags = testutil.WithPartition(cmdFlags)
		cmdFlags = testutil.WithShow(cmdFlags)
		if cliFlags != nil {
			cmdFlags = testutil.CombineFlagers(cmdFlags, cliFlags)
		}

		for _, property := range properties {
			cmdFlags = testutil.WithProperty(cmdFlags, property)
		}
		output, err := testutil.RunCliLoad(ctx, cmdFlags)
		return string(output), err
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

	removeJob := func(jobId string) string {
		flags := testutil.WithArgument(testutil.EmptyFlag(), jobId)
		_, _ = testutil.RunCliStop(ctx, flags)
		output, err := testutil.RunCliRemove(ctx,
			testutil.WithArgument(testutil.EmptyFlag(), jobId))
		Expect(err).To(BeNil())
		return string(output)
	}

	It("gpsscli load job with property", func() {
		testutil.WriteToTopic([]string{"1", "2"}, "localhost:9092", "test1_for_command_test", 0, 0, true)

		jobConfigFile := testutil.GetTestDataPath("simple_correct_with_properties.yml")
		output, err := loadJobsWithProperties(nil, jobConfigFile, "dbhost=localhost", "topic=test1_for_command_test")
		Expect(err).To(BeNil())
		fmt.Println(output)

		statusChanged := waitStatus("simple_correct_with_properties", testutil.JobSuccessMsg, 10)
		Expect(statusChanged).To(BeTrue())

		result := make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result).To(Equal([]string{"1", "2"}))
		removeJob("simple_correct_with_properties")
	})

	It("gpsscli load multiple jobs", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())
		job1Source := job1Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"1", "2"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())
		job2Source := job2Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"3", "4", "5"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		output, err := loadJobs(nil, job1ConfigFile, job2ConfigFile)
		Expect(err).To(BeNil())
		fmt.Println(output)

		statusChanged := waitStatus("simple_correct_1", testutil.JobSuccessMsg, 10)
		Expect(statusChanged).To(BeTrue())

		statusChanged = waitStatus("simple_correct_2", testutil.JobSuccessMsg, 10)
		Expect(statusChanged).To(BeTrue())

		result := make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result).To(Equal([]string{"1", "2"}))

		result = make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_2_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(3))
		Expect(result).To(Equal([]string{"3", "4", "5"}))

		removeJob("simple_correct_1")
		removeJob("simple_correct_2")
	})

	It("gpsscli load multiple jobs with jobName", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		job2ConfigFile := testutil.GetTestDataPath("simple_correct_2.yml")

		cliFlags := testutil.EmptyFlag()
		cliFlags = testutil.WithJobName(cliFlags, "job_name")
		output, err := loadJobs(cliFlags, job1ConfigFile, job2ConfigFile)
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring(`exit status 1`))
		Expect(output).To(ContainSubstring(`Error: Can not set job name when submit multiple jobs`))
	})

	It("gpsscli load job with authentication enabled", func() {
		//start gpss with auth enabled config file
		testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
		serverConfigFile := testutil.GetTestDataPath("gpss_cli_test_auth.json")
		var flag = testutil.EmptyFlag()
		testutil.WithConfig(flag, serverConfigFile)
		sconfig, err := common.GetConfig(serverConfigFile)
		if err != nil {
			Fail(err.Error())
		}
		gpssCommand, err = testutil.StartGpssServerWithConfigNoOutput(ctx, sconfig)
		Expect(err).To(BeNil())
		//load job with username and password
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		cliFlags := testutil.EmptyFlag()
		cliFlags = testutil.WithJobName(cliFlags, "job_name")
		cliFlags = testutil.WithUserName(cliFlags, "cliAuth")
		cliFlags = testutil.WithPassword(cliFlags, "666")
		_, err = loadJobs(cliFlags, job1ConfigFile)
		Expect(err).To(BeNil())
		//need to remove job with auth info instead of execute AfterSuite
		flags := testutil.WithArgument(testutil.EmptyFlag(), "job_name")
		flags = testutil.WithUserName(flags, "cliAuth")
		flags = testutil.WithPassword(flags, "666")
		_, err = testutil.RunCliRemove(ctx, flags)
		Expect(err).To(BeNil())
		// need to stop auth enabled gpss
		testutil.ShutdownGpssAndSaveCoverageProfile(gpssCommand)
		gpssCommand, _, err = testutil.StartDefaultGpssServer(suiteContext, testutil.EmptyFlag())
		Expect(err).To(BeNil())
	})

	It("gpsscli load job without --show flag", func() {
		configFile := testutil.GetTestDataPath("simple_correct_1.yml")

		jobName := "load_without_show"
		cmdFlags := testutil.EmptyFlag()
		cmdFlags = testutil.WithArgument(cmdFlags, configFile)
		cmdFlags = testutil.WithJobName(cmdFlags, jobName)
		cmdFlags = testutil.WithQeof(cmdFlags)
		cmdFlags = testutil.WithPartition(cmdFlags)
		output, err := testutil.RunCliLoad(ctx, cmdFlags)
		Expect(err).To(BeNil())
		Expect(string(output)).To(ContainSubstring("flag --partition should with --show for load command"))
		Expect(string(output)).To(ContainSubstring(fmt.Sprintf("job %s is started", jobName)))
		removeJob(jobName)
	})

	It("gpsscli load multiple jobs", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		job1Config, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())
		job1Source := job1Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"1", "2"}, job1Source.Brokers, job1Source.Topic, 0, 0, true)

		job2ConfigFile := testutil.GetTestDataPath("simple_correct_2.yml")
		job2Config, err := jobconfig.ParseConfig(job2ConfigFile)
		Expect(err).To(BeNil())
		job2Source := job2Config.ForeignSourceKafka.Source
		testutil.WriteToTopic([]string{"3", "4", "5"}, job2Source.Brokers, job2Source.Topic, 0, 0, true)

		// make job2ConfigFile running
		job2Id := submitJob(ctx, job2ConfigFile, "")
		_ = startJob(ctx, job2Id, false, false)
		statusChanged := waitStatus(job2Id, testutil.JobRunningMsg, 10)
		Expect(statusChanged).To(BeTrue())

		// job2ConfigFile is ahead of job1ConfigFile, because summitting
		// job2ConfigFile will fail
		output, err := loadJobs(nil, job2ConfigFile, job1ConfigFile)
		fmt.Println(output)
		Expect(err).NotTo(BeNil())

		statusChanged = waitStatus("simple_correct_1", testutil.JobSuccessMsg, 10)
		Expect(statusChanged).To(BeTrue())

		result := make([]string, 0)
		_ = testDB.Select(&result, "SELECT c1 FROM tbl_1_column_text ORDER BY c1")
		Expect(len(result)).To(Equal(2))
		Expect(result).To(Equal([]string{"1", "2"}))
	})

})
