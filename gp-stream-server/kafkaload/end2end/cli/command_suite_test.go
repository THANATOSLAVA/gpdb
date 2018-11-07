package end2endCli

import (
	"os/exec"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestCommand(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Command Suite")
}

var _ = Describe("gpkafkaload command test", func() {

	var kafkaloaderPath = "../../../cli/gpkafka"
	Describe("gpakfakaload command reports error", func() {
		It("gpkafka load extra args", func() {
			command := exec.Command(kafkaloaderPath, "load", "configFileName", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load extra args with flag", func() {
			command := exec.Command(kafkaloaderPath, "load", "configFileName", "extraArg", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "load")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load no config file arg with flag", func() {
			command := exec.Command(kafkaloaderPath, "load", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load extra flags", func() {
			command := exec.Command(kafkaloaderPath, "load", "configFileName", "--quit-at-eof", "--extra-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --extra-flag")).To(BeTrue())
		})
		It("gpkafka load wrong flag", func() {
			command := exec.Command(kafkaloaderPath, "load", "configFileName", "--wrong-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --wrong-flag")).To(BeTrue())
		})
		It("wrong subcommand", func() {
			command := exec.Command(kafkaloaderPath, "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown command \"xx\" for \"gpkafka\"")).To(BeTrue())
		})

		It("gpkafka check no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "check")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "check needs one config file for command")).To(BeTrue())
		})
	})

})
