package kafkaconfig

import (
	"strings"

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

	Context("GetConfigKey", func() {
		var (
			db     string
			schema string
			table  string
			topic  string
		)

		var fakeConfig = func() *Config {
			cfg := new(Config)
			cfg.Database = db
			cfg.Kafka.Metadata.Schema = schema
			cfg.Kafka.Output.Table = table
			cfg.Kafka.Input.Source.Topic = topic
			return cfg
		}

		BeforeEach(func() {
			db = "fake_db"
			schema = "fake_schema"
			table = "fake_table"
			topic = "take_topic"
		})

		It("same config", func() {
			cfg1 := fakeConfig()
			cfg2 := fakeConfig()
			Expect(GetConfigKey(cfg1)).To(Equal(GetConfigKey(cfg2)))
		})

		It("different database", func() {
			cfg1 := fakeConfig()
			db = "another_fake_db"
			cfg2 := fakeConfig()
			Expect(GetConfigKey(cfg1)).NotTo(Equal(GetConfigKey(cfg2)))
		})
	})

	Context("Config GetFields", func() {
		It("GetKafkaOutputTable", func() {
			cfg := new(Config)
			table := "fake_table"
			cfg.Kafka.Output.Table = table
			result := cfg.GetKafkaOutputTable()
			Expect(result).To(Equal(table))
		})
	})

	Context("DefaultHistoryTableProvider GetHistoryTable", func() {
		var dhtp HistoryTableProvider
		BeforeEach(func() {
			dhtp = NewDefaultHistoryTableProvider()
		})

		It("nil config", func() {
			result := dhtp.GetHistoryTable(nil)
			Expect(result).To(Equal(""))
		})
		It("normal", func() {
			cfg := new(Config)
			cfg.Database = "fake_db"
			cfg.Kafka.Metadata.Schema = "fake_schema"
			cfg.Kafka.Output.Table = "fake_table"
			cfg.Kafka.Input.Source.Topic = "fake_topic"
			result := dhtp.GetHistoryTable(cfg)
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), GetConfigKey(cfg)}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
	})
})
