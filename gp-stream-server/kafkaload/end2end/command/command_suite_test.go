package end2end_test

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

var _ = Describe("gpkafkaload command test", func() {

	var kafkaloaderPath = "../../../gpkafkaload.test"
	Describe("gpakfakaload command reports error", func() {
		It("extra args", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "configFileName", "--kafka-args", "extraArg")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Usage: \"kafkaloader <config file>\"")).To(BeTrue())
		})
		It("extra args with flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "configFileName", "--kafka-args", "extraArg", "--kafka-args", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Usage: \"kafkaloader <config file>\"")).To(BeTrue())
		})
		It("no config file arg", func() {
			command := exec.Command(kafkaloaderPath)
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Usage: \"kafkaloader <config file>\"")).To(BeTrue())
		})
		It("no config file arg with flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "Usage: \"kafkaloader <config file>\"")).To(BeTrue())
		})
		It("extra flags", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "configFileName", "--kafka-args", "--quit-at-eof", "--kafka-args", "--extra-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --extra-flag")).To(BeTrue())
		})
		It("wrong flag", func() {
			command := exec.Command(kafkaloaderPath, "--kafka-args", "configFileName", "--kafka-args", "--wrong-flag")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "unknown flag: --wrong-flag")).To(BeTrue())
		})
	})

})
