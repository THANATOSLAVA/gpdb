package end2endCommand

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

	var kafkaloaderPath = "../../../gpkafkaload.test"
	Describe("gpakfakaload command reports error", func() {
		It("gpkafka load extra args", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "configFileName", "--kafka-args", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load extra args with flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "configFileName", "--kafka-args", "extraArg", "--kafka-args", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load no config file arg with flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
		It("gpkafka load extra flags", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "configFileName", "--kafka-args", "--quit-at-eof", "--kafka-args", "--extra-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --extra-flag")).To(BeTrue())
		})
		It("gpkafka load wrong flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "load", "--kafka-args", "configFileName", "--kafka-args", "--wrong-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --wrong-flag")).To(BeTrue())
		})
		It("wrong subcommand", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "xx")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown command \"xx\" for \"gpkafka\"")).To(BeTrue())
		})

		It("gpkafka check no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "check")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "load needs one config file for command")).To(BeTrue())
		})
	})

})
