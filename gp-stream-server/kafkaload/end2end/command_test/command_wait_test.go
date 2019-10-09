package end2end

import (
	"fmt"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("gpsscli wait command test", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
		DropHistoryTables(TestdbConn)
		DropExternalTables(TestdbConn)
	})
	It("Wait for a job that's never started", func() {
		configFile := GetConfigPath("simple_correct.yml")
		jobname := fmt.Sprintf("testjob%v", time.Now().UnixNano())
		RunCommand(GetCliPath(), "submit", "--name", jobname, configFile)
		RunCommand(GetCliPath(), "wait", jobname)
	})

	It("Wait for a job that's already finished(stopped)", func() {
		configFile := GetConfigPath("simple_correct.yml")
		jobname := fmt.Sprintf("testjob%v", time.Now().UnixNano())
		config := ParseConfigForTest(configFile)
		source := &config.Kafka.Input.Source
		TruncateTopic(source.Brokers, source.Topic, []int32{0})
		RunCommand(GetCliPath(), "submit", "--name", jobname, configFile)
		RunCommand(GetCliPath(), "start", "--quit-at-eof", jobname)
		RunCommand(GetCliPath(), "wait", jobname)
		// run wait command again when the job is stopped
		RunCommand(GetCliPath(), "wait", jobname)
	})
})
