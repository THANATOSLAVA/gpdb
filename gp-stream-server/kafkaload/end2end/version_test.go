package end2end

import (
	"os/exec"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

var _ = Describe("test gpkafka get version command", func() {
	It("test gpkafka version result equals git commit id", func() {
		command := exec.Command("../../getversion")
		output, err := command.CombinedOutput()
		versionID := string(output)
		if err != nil {
			gplog.Warn("getversion error %v", err)
		}
		gpkafkaVersion, err := KafkaVersion()
		if err != nil {
			Fail(err.Error())
		}
		Expect(strings.Contains(gpkafkaVersion, versionID)).To(BeTrue())

	})

})
