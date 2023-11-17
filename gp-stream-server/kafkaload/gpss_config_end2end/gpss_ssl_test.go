package end2end_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("gpss ssl config test", func() {

	Describe("gpss ssl tests", func() {
		var gpssProcess *os.Process
		BeforeEach(func() {
		})
		AfterEach(func() {
			if gpssProcess != nil {
				Expect(gpssProcess.Kill()).Should(Succeed())
			}
		})

		It("gpss runs with ssl and gpkafka submit can not connect to it", func() {
			cmd := exec.Command(gpssPath, "config/ssl.json")
			if err := cmd.Start(); err != nil {
				Fail(fmt.Sprintf("Could not run gpss: %v", err))
			}
			time.Sleep(3 * time.Second)
			gpssProcess = cmd.Process
			cmd = exec.Command("../../gpsscli", "submit", "config/simple_correct.yml")
			output, _ := cmd.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("error reading server preface"))
		})
		It("gpss run without ssl", func() {
			cmd := exec.Command(gpssPath, "config/ssl_false.json")
			if err := cmd.Start(); err != nil {
				Fail(fmt.Sprintf("Could not run gpss: %v", err))
			}
			time.Sleep(3 * time.Second)
			gpssProcess = cmd.Process
			cmd = exec.Command("../../gpsscli", "submit", "config/simple_correct.yml")
			output, _ := cmd.CombinedOutput()
			Expect(strings.Contains(string(output), "JobID")).To(BeTrue())
		})
	})
})
