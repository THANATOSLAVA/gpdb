package end2end

import (
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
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
		testhelper.AssertQueryRuns(testdbConn.Connection(), "DROP TABLE IF EXISTS gpkafka_tbl_1_column_text_b1dbe41a07afee9cdafd47018f70b783;")
	})
	Describe("gpdb is not available ", func() {
		It("stop gpdb when gpkafka is running, then gpkafka can exit", func() {
			testhelper.AssertQueryRuns(testdbConn.Connection(), "CREATE TABLE tbl_1_column_text(c1 TEXT);")
			configFile := getConfigPath("simple_correct.yml")
			config := ParseConfig(configFile)
			createTopic(config.Kafka.Input.Source.Topic, 1)
			process, _, buf := kafkaLoader(configFile)

			//stop gpdb
			command := exec.Command("sudo", "-u", "gpadmin", "-E", "./stop_gpdb.bash")
			output, err := command.CombinedOutput()
			if err != nil {
				gplog.Debug("gpstop error %v", err)
			}
			gplog.Debug(string(output))
			defer startGpdb()

			c := make(chan int)
			var state *os.ProcessState

			go func() {
				state, _ = process.Wait()
				c <- 0
			}()
			select {
			case <-c:
				output := buf.String()
				gplog.Debug(output)
				Expect(state).ToNot(BeNil())
				Expect(state.Exited()).To(BeTrue())
				Expect(state.Success()).To(BeFalse())
				Expect(strings.Contains(output, "Failed to execute SQL")).To(BeTrue())
			case <-time.After(time.Second * 3):
				process.Kill()
				Fail("timeout")
			}

		})
	})
})
