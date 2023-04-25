package end2endcli

import (
	"fmt"
	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/operating"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	. "github.com/pivotal/gp-stream-server/kafkaload/end2end/test_utils"
)

func TestCommand(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Command Suite")
}

var _ = BeforeEach(func() {
	ProjectPath = "../../../"
	fmt.Println(time.Now(), "Test started:", CurrentGinkgoTestDescription().TestText)
})

var _ = AfterEach(func() {
	fmt.Println(time.Now(), "Test finished:", CurrentGinkgoTestDescription().TestText)
})

var kafkaloaderPath = "../../../gpsscli"
var _ = Describe("cli command test", func() {

	Describe("cli submit command test", func() {
		It("cli submit no config file arg", func() {
			command := exec.Command(kafkaloaderPath, "submit")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("A config file is needed"))
		})

		It("gpsscli submit --id-only flag is hidden", func() {
			command := exec.Command(kafkaloaderPath, "submit", "--help")
			output, _ := command.CombinedOutput()
			Expect(string(output)).NotTo(ContainSubstring("--id-only"))
		})

		//using --property and -p flag together
		It("gpsscli submit config file with properties, {{port}} is configed by -p, but not existing in config file", func() {
			command := exec.Command(kafkaloaderPath, "submit", GetConfigPath("simple_correct_with_properties.yml"), "--property", "dbhost=localhost", "-p", "topic=test", "-p", "port=9000")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("can not find property {{port}} in config file"))
		})

		//using --property
		It("gpsscli submit config file with properties, case sensitive", func() {
			command := exec.Command(kafkaloaderPath, "submit", GetConfigPath("simple_correct_with_properties.yml"), "--property", "DBHost=localhost", "--property", "topic=test")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("property {{dbhost}} is not set"))
		})

		It("gpsscli load config file with properties, {{port}} is configed by -p, but not existing in config file", func() {
			command := exec.Command(kafkaloaderPath, "load", GetConfigPath("simple_correct_with_properties.yml"), "--property", "dbhost=localhost", "-p", "topic=test", "-p", "port=9000")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("can not find property {{port}} in config file"))
		})

		It("gpsscli load config file with properties, case sensitive", func() {
			command := exec.Command(kafkaloaderPath, "load", GetConfigPath("simple_correct_with_properties.yml"), "--property", "DBHost=localhost", "--property", "topic=test")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("property {{dbhost}} is not set"))
		})

		It("gpsscli dryrun config file with properties, {{port}} is configed by -p, but not existing in config file", func() {
			command := exec.Command(kafkaloaderPath, "dryrun", GetConfigPath("simple_correct_with_properties.yml"), "--property", "dbhost=localhost", "-p", "topic=test", "-p", "port=9000")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("can not find property {{port}} in config file"))
		})

		It("gpsscli dryrun config file with properties, case sensitive", func() {
			command := exec.Command(kafkaloaderPath, "dryrun", GetConfigPath("simple_correct_with_properties.yml"), "--property", "DBHost=localhost", "--property", "topic=test")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("property {{dbhost}} is not set"))
		})
	})

	Describe("cli start command test", func() {
		It("cli start no jobID with flag", func() {
			command := exec.Command(kafkaloaderPath, "start", "--quit-at-eof")
			output, _ := command.CombinedOutput()
			Expect(strings.Contains(string(output), "A job ID is needed")).To(BeTrue())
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

	Describe("gpsscli command log dir test", func() {
		It("gpsscli submit log to /tmp", func() {
			var gpsscliLogDir = "/tmp/gpsscli/"
			os.Remove(gpsscliLogDir)
			err := os.MkdirAll(gpsscliLogDir, 0755)
			Expect(err).Should(BeNil())
			command := exec.Command(kafkaloaderPath, "submit", "--log-dir", gpsscliLogDir, "xx")
			output, _ := command.CombinedOutput()
			Expect(string(output)).To(ContainSubstring("open xx: no such file or directory"))

			timestamp := operating.System.Now().Format(gpss.DateTimeStampForLogger[:8])
			fileNamePrefix := "gpsscli_" + timestamp
			Expect(testutil.HasFileWithPrefix(gpsscliLogDir, fileNamePrefix)).To(BeTrue())
		})
	})
})
