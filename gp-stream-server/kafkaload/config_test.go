package kafkaload

import (
	"fmt"
	"os"
	"path"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

func TestConfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "parse yaml config file")
}

func getConfigPath(configFile string) string {
	return path.Join("config", configFile)
}

var _ = Describe("config test", func() {
	BeforeEach(func() {
		gplog.InitializeLogging("gpkafkaload", "")
	})

	It("parse correct yaml config file", func() {
		hostname, _ := os.Hostname()
		configFile := getConfigPath("simple_correct.yml")
		config := ParseConfig(configFile)
		Expect(config.Database).To(Equal("testdb"))
		Expect(config.User).To(Equal("gpadmin"))
		Expect(config.Host).To(Equal("localhost"))
		Expect(config.Port).To(Equal(15432))
		Expect(config.Kafka.Input.Source.Brokers).To(Equal("localhost:9092"))
		Expect(config.Kafka.Input.Source.Topic).To(Equal("test"))
		Expect(config.Kafka.Input.Columns).To(Equal([]Column{{Name: "c1"}, {Name: "c2"}}))
		Expect(config.Kafka.Input.Format).To(Equal("csv"))
		Expect(config.Kafka.Input.ErrorLimit).To(Equal("25"))
		Expect(config.Kafka.Output.Table).To(Equal("tbl_1_column_text"))

		//Use default value
		Expect(config.Kafka.Output.Schema).To(Equal("public"))
		Expect(config.Kafka.Input.LocalHostname).To(Equal(hostname))
		Expect(config.Kafka.Input.LocalPort).To(Equal("8080"))
	})

	It("config file does not exist", func() {
		configFile := "config_file_doesnot_exist.yml"
		errorMsg := fmt.Sprintf("Failed to read config file \"%s\": open %s: no such file or directory", configFile, configFile)

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfig(configFile)
	})

	It("config file of illegal format", func() {
		configFile := getConfigPath("config_test_illegal_format.yml")
		errorMsg := fmt.Sprintf("Failed to parse config file \"%s\": yaml: line 2: mapping values are not allowed in this contex", configFile)

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfig(configFile)
	})

	It("config file missing required fields", func() {
		configFile := getConfigPath("config_test_missing_host_field.yml")
		defer testhelper.ShouldPanicWithMessage(`Failed to parse config file: missing Host`)
		ParseConfig(configFile)
	})

	It("config file have extra keys", func() {
		configFile := getConfigPath("config_test_extra_field.yml")
		errorMsg := fmt.Sprintf("Failed to parse config file \"%s\": yaml: unmarshal errors:\n  line 5: field EXTRA_FIELD not found in type kafkaload.Config", configFile)

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfig(configFile)
	})

	It("config file have duplicate keys", func() {
		configFile := getConfigPath("config_test_duplicate_field.yml")
		errorMsg := fmt.Sprintf("Failed to parse config file \"%s\": yaml: unmarshal errors:\n  line 5: field USER already set in type kafkaload.Config", configFile)

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfig(configFile)
	})

	It("config file have columns type", func() {
		configFile := getConfigPath("config_test_columns_with_type.yml")
		config := ParseConfig(configFile)
		Expect(config.Kafka.Input.Columns).To(Equal([]Column{{Name: "c1", Type: "BIGINT[]"},
			{Name: "c2", Type: "BIGINT"},
			{Name: "c3", Type: "decimal(0,5)"},
			{Name: "c4", Type: "decimal(0,5)[]"},
			{Name: "c5", Type: "CHAR"},
			{Name: "c6", Type: "CHAR[]"},
			{Name: "c7", Type: "CHAR(20)"},
			{Name: "c8", Type: "CHAR(20)[]"}}))
	})

	It("config file have unsupported columns type", func() {
		configFile := getConfigPath("config_test_columns_with_unsupported_type.yml")
		errorMsg := "config file have unsupported columns type: unsupported"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfig(configFile)
	})
})
