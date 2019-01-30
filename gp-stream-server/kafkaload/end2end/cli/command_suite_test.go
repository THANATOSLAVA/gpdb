package end2endCli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/operating"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestCommand(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Command Suite")
}

var _ = BeforeEach(func() {
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

var kafkaloaderPath = "../../../cli/gpsscli"
var _ = Describe("cli command test", func() {

	Describe("cli submit command test", func() {
		It("cli submit extra args", func() {
			command := exec.Command(kafkaloaderPath, "submit", "configFileName", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "A config file is needed")).To(BeTrue())
		})
		It("cli submit no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "submit")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "A config file is needed")).To(BeTrue())
		})
	})

	Describe("cli start command test", func() {
		It("cli start extra args with flag", func() {
			command := exec.Command(kafkaloaderPath, "start", "jobID", "extraArg", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Job name is needed")).To(BeTrue())
		})
		It("cli start no jobID with flag", func() {
			command := exec.Command(kafkaloaderPath, "start", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Job name is needed")).To(BeTrue())
		})
		It("cli start extra flags", func() {
			command := exec.Command(kafkaloaderPath, "start", "jobID", "--quit-at-eof", "--extra-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --extra-flag")).To(BeTrue())
		})
		It("cli start wrong flag", func() {
			command := exec.Command(kafkaloaderPath, "start", "jobID", "--wrong-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --wrong-flag")).To(BeTrue())
		})
		It("wrong subcommand", func() {
			command := exec.Command(kafkaloaderPath, "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown command \"xx\" for \"gpsscli\"")).To(BeTrue())
		})
	})

	Describe("cli list command test", func() {
		It("cli list extra args with flag", func() {
			command := exec.Command(kafkaloaderPath, "list", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Invalid args for list command")).To(BeTrue())
		})
	})

	Describe("gpsscli history command test", func() {
		It("gpsscli no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "history")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "History needs one config file for command")).To(BeTrue())
		})
	})

	Describe("gpsscli command log dir test", func() {
		It("gpsscli submit log to /tmp", func() {
			var gpsscliLogDir = "/tmp/gpsscli/"
			os.Remove(gpsscliLogDir)
			err := os.MkdirAll(gpsscliLogDir, 0755)
			Expect(err).Should(BeNil())
			command := exec.Command(kafkaloaderPath, "submit", "--log-dir", gpsscliLogDir, "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Failed to read config file \"xx\": open xx: no such file or directory")).To(BeTrue())
			timestamp := operating.System.Now().Format("20060102")
			filename := fmt.Sprintf("%sgpsscli_%s.log", gpsscliLogDir, timestamp)
			_, err = os.Stat(filename)
			Expect(err).Should(BeNil())
		})
	})

	Describe("gpsscli submit --id-only flag is hidden", func() {
		It("gpsscli submit --id-only flag is hidden", func() {
			command := exec.Command(kafkaloaderPath, "submit", "--help")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "--id-only")).To(BeFalse())
		})
	})
})
