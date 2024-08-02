package end2end

import (
	"os/exec"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("test gpkafka get version command", func() {
	It("test gpkafka version result equals git commit id", func() {
		command := exec.Command("../../getversion")
		output, err := command.CombinedOutput()
		versionID := string(output)
		if err != nil {
			gpss.Glogger.Warn("getversion error %v", err)
		}
		gpkafkaVersion, err := KafkaVersion()
		if err != nil {
			Fail(err.Error())
		}
		Expect(gpkafkaVersion).To(ContainSubstring(versionID))
	})

})
