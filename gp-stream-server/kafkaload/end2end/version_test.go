package end2end

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"os/exec"
	"strings"
)

var _ = Describe("test gpkafka get version command", func() {
	It("test gpkafka version result equals git commit id", func() {
		command := exec.Command("../../getversion")
		output, err := command.CombinedOutput()
		versionId := string(output)
		if err != nil {
			gplog.Debug("gpstart error %v", err)
		}
		gpkafkaVersion, err := kafkaVersion()
		if err != nil {
			Fail(err.Error())
		}
		Expect(strings.Contains(gpkafkaVersion, versionId)).To(BeTrue())

	})

})
