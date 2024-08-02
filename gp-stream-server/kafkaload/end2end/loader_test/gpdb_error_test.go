package load

import (
	"os/exec"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

func startGpdb() {

	//start gpdb
	command := exec.Command("./start_gpdb.bash")
	output, err := command.CombinedOutput()
	if err != nil {
		gpss.Glogger.Debug("gpstart error %v", err)
	}
	gpss.Glogger.Debug(string(output))
}

var _ = Describe("gpdb is not available", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(TestdbConn, "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(TestdbConn)
	})
	Describe("gpdb is not available ", func() {
		It("stop gpdb when gpkafka is running, then gpkafka can exit", func() {
			testhelper.AssertQueryRuns(TestdbConn, "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := GetConfigPath("simple_correct.yml")
			config := ParseConfigForTest(configFile)

			source := &config.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			ctrl := Loader.KafkaLoader(configFile)
			defer func() {
				// gpsscli may have exited, so no need to call command.Wait() and check error
				_, _ = KafkaStopEOF(ctrl.JobID())
			}()
			jobID := ctrl.JobID()

			//stop gpdb
			command := exec.Command("./stop_gpdb.bash")
			output, err := command.CombinedOutput()
			if err != nil {
				gpss.Glogger.Debug("gpstop error %v", err)
			}
			gpss.Glogger.Debug(string(output))
			defer startGpdb()
			res, _ := KafkaWait(jobID)
			Expect(strings.Contains(res, "bad connection")).To(BeTrue())
		})
	})
})
