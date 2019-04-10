package kafkaconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
)

var _ = Describe("config test", func() {
	It("parse non exist yaml config file", func() {
		defer testhelper.ShouldPanicWithMessage("Failed to read config file")
		ParseConfig("non_exist")
	})

	It("invalid version", func() {
		defer testhelper.ShouldPanicWithMessage("Invalid version number")
		path := getConfigPath("config_test_invalid_version.yml")
		ParseConfig(path)
	})

	It("illegal version", func() {
		defer testhelper.ShouldPanicWithMessage("Failed to get config version")
		path := getConfigPath("config_test_illegal_version.yml")
		ParseConfig(path)
	})

	It("config file interval is smaller than poll timeout, set poll timeout to interval", func() {
		configFile := getConfigPath("config_test_interval_smaller_than_poll_timeout.yml")

		config := ParseConfig(configFile)
		Expect(config.Kafka.Commit.Interval).To(Equal("200"))
		Expect(config.Kafka.Poll.Timeout).To(Equal(config.Kafka.Commit.Interval))
	})
})
