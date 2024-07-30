package cli_test

import (
	"context"
	"path"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var configPath = "../testdata"

func getConfigPath(configFile string) string {
	return path.Join(configPath, configFile)
}

var _ = Describe("gpsscli dryrun job tests", func() {
	var ctx context.Context
	var cancelFunc context.CancelFunc

	BeforeEach(func() {
		ctx, cancelFunc = context.WithTimeout(context.Background(), 2*time.Second)
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(testDB, "DROP TABLE IF EXISTS tbl_2_column_text;")
		testutil.DropKafkaHistoryTables(testDB)
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		testhelper.AssertQueryRuns(testDB, "CREATE TABLE tbl_2_column_text(c1 TEXT);")
	})

	AfterEach(func() {
		cancelFunc()
		time.Sleep(2 * time.Second)
	})

	dryRunJobs := func(configFiles ...string) (string, error) {
		cmdFlags := testutil.EmptyFlag()
		for _, configFile := range configFiles {
			cmdFlags = testutil.WithArgument(cmdFlags, configFile)
		}
		output, err := testutil.RunCliDryRun(ctx, cmdFlags)
		return string(output), err
	}
	It("gpsscli dryrun job without history table", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_dryrunjob_without_history_table.yml")
		_, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())
		output, err := dryRunJobs(job1ConfigFile)
		Expect(err).NotTo(BeNil())
		Expect(output).NotTo(ContainSubstring(`got error from Dryrun RPC`))
	})

	It("gpsscli dryrun job", func() {
		job1ConfigFile := testutil.GetTestDataPath("simple_correct_1.yml")
		_, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())
		output, err := dryRunJobs(job1ConfigFile)
		Expect(err).NotTo(BeNil())
		Expect(output).NotTo(ContainSubstring(`got error from Dryrun RPC`))
	})

	It("gpsscli dryrun job with property", func() {
		cmdFlags := testutil.EmptyFlag()
		cmdFlags = testutil.WithArgument(cmdFlags, getConfigPath("simple_correct_with_properties.yml"))
		databaseHost := "dbhost=localhost"
		cmdFlags = testutil.WithProperty(cmdFlags, databaseHost)
		topicName := "topic=test1_for_command_test"
		cmdFlags = testutil.WithProperty(cmdFlags, topicName)
		output, err := testutil.RunCliDryRun(ctx, cmdFlags)
		Expect(err).NotTo(BeNil())
		Expect(string(output)).NotTo(ContainSubstring(`got error from Dryrun RPC`))
	})

	It("gpsscli dryrun job with job name", func() {
		cmdFlags := testutil.EmptyFlag()
		cmdFlags = testutil.WithArgument(cmdFlags, getConfigPath("simple_correct_1.yml"))
		cmdFlags = testutil.WithJobName(cmdFlags, "another_job_name")
		output, err := testutil.RunCliDryRun(ctx, cmdFlags)
		Expect(err).NotTo(BeNil())
		Expect(string(output)).NotTo(ContainSubstring(`got error from Dryrun RPC`))
	})

	It("gpsscli dryrun job property not set", func() {
		cmdFlags := testutil.EmptyFlag()
		cmdFlags = testutil.WithArgument(cmdFlags, getConfigPath("simple_correct_with_properties.yml"))
		databaseHost := "dbhost=localhost"
		cmdFlags = testutil.WithProperty(cmdFlags, databaseHost)
		output, err := testutil.RunCliDryRun(ctx, cmdFlags)
		Expect(err).NotTo(BeNil())
		Expect(string(output)).To(ContainSubstring(`parse config file failed: ../testdata/simple_correct_with_properties.yml: property {{topic}} is not set`))
	})

	PIt("gpsscli dryrun job with special characters", func() {
		job1ConfigFile := testutil.GetTestDataPath("dryrun_avro_job.yml")
		_, err := jobconfig.ParseConfig(job1ConfigFile)
		Expect(err).To(BeNil())
		output, err := dryRunJobs(job1ConfigFile)
		Expect(err).NotTo(BeNil())
		Expect(output).NotTo(ContainSubstring(`got error from Dryrun RPC`))
		// The output should contain the correct password string
		Expect(output).To(ContainSubstring(`!@#,$%^&*123`))
	})
})
