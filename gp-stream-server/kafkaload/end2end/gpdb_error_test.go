package end2end

import (
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

func startGpdb() {

	//start gpdb
	command := exec.Command("sudo", "-u", "gpadmin", "-E", "./start_gpdb.bash")
	output, err := command.CombinedOutput()
	if err != nil {
		gplog.Debug("gpstart error %v", err)
	}
	gplog.Debug(string(output))
}

var _ = Describe("gpdb is not available", func() {
	BeforeEach(func() {
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS tbl_1_column_text;")
		DropHistoryTables(testdbConn.Connection())
	})
	Describe("gpdb is not available ", func() {
		It("stop gpdb when gpkafka is running, then gpkafka can exit", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)

			source := &config.Kafka.Input.Source
			TruncateTopic(source.Brokers, source.Topic, []int32{0})

			_, jobID, _ := kafkaLoader(configFile)

			//stop gpdb
			command := exec.Command("sudo", "-u", "gpadmin", "-E", "./stop_gpdb.bash")
			output, err := command.CombinedOutput()
			if err != nil {
				gplog.Debug("gpstop error %v", err)
			}
			gplog.Debug(string(output))
			defer startGpdb()
			res, _ := kafkaWait(jobID)
			Expect(strings.Contains(res, "bad connection")).To(BeTrue())
		})
	})
})
