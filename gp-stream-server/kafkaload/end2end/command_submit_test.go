package end2end

import (
	//"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"os/exec"
	"strings"
)

var _ = Describe("gpkafka submit job tests", func() {
	Describe("gpkafka submit job tests", func() {

		It("gpkafka sumit a correct job two times", func() {

			configFile := getConfigPath("simple_correct.yml")
			command := exec.Command(kafkaloaderPath, "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
			command = exec.Command(kafkaloaderPath, "submit", configFile)
			output, _ = command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "JobID:")).To(BeTrue())
		})
		It("gpkafka sumit a wrong job config", func() {

			configFile := getConfigPath("config_test_invalid_max_row.yml")
			command := exec.Command(kafkaloaderPath, "submit", configFile)
			output, _ := command.CombinedOutput()
			gplog.Debug(string(output))
			Expect(strings.Contains(string(output), "Invalid config parameter 'Kafka.Commit.Max_row'")).To(BeTrue())
		})
	})
})
