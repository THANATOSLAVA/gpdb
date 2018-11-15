package end2endCli

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"os/exec"
	"strings"
	"testing"
)

func TestCommand(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Command Suite")
}

var KafkaloaderPath = "../../../cli/gpkafka"
var _ = Describe("cli command test", func() {

	Describe("cli submit command test", func() {
		It("cli submit extra args", func() {
			command := exec.Command(KafkaloaderPath, "submit", "configFileName", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "A config file is needed")).To(BeTrue())
		})
		It("cli submit no config file arg", func() {
			command := exec.Command(KafkaloaderPath, "submit")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "A config file is needed")).To(BeTrue())
		})
	})

	Describe("cli start command test", func() {
		It("cli start extra args with flag", func() {
			command := exec.Command(KafkaloaderPath, "start", "jobID", "extraArg", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Job name is needed")).To(BeTrue())
		})
		It("cli start no jobID with flag", func() {
			command := exec.Command(KafkaloaderPath, "start", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Job name is needed")).To(BeTrue())
		})
		It("cli start extra flags", func() {
			command := exec.Command(KafkaloaderPath, "start", "jobID", "--quit-at-eof", "--extra-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --extra-flag")).To(BeTrue())
		})
		It("cli start wrong flag", func() {
			command := exec.Command(KafkaloaderPath, "start", "jobID", "--wrong-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --wrong-flag")).To(BeTrue())
		})
		It("wrong subcommand", func() {
			command := exec.Command(KafkaloaderPath, "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown command \"xx\" for \"gpkafka\"")).To(BeTrue())
		})
	})

	Describe("gpkafka command test", func() {
		It("gpkafka check no config file arg", func() {
			command := exec.Command(KafkaloaderPath, "check")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "check needs one config file for command")).To(BeTrue())
		})
	})

})
