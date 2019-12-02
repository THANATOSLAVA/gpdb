package kafkaconfig

import (
	"os"
	"path"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

func getConfigPath(configFile string) string {
	return path.Join("config", configFile)
}

func checkKafkaProperty(properties map[string]string) {
	Expect(len(properties)).To(Equal(2))
	v, ok := properties["api.version.request"]
	Expect(ok).To(Equal(true))
	Expect(v).To(Equal("false"))
	v, ok = properties["broker.version.fallback"]
	Expect(ok).To(Equal(true))
	Expect(v).To(Equal("0.8.2.1"))
}

type ParseConfigFromFile func(string) *Config

var _ = Describe("config test", func() {

	Context("Config is correct", func() {
		It("parse correct yaml config file", func() {
			hostname, _ := os.Hostname()
			configFile := getConfigPath("config_test_simple_correct.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.DBConnection.Database).To(Equal("testdb"))
			Expect(config.DBConnection.User).To(Equal("gpadmin"))
			Expect(config.DBConnection.Password).To(Equal("password"))
			Expect(config.DBConnection.Host).To(Equal("localhost"))
			Expect(config.DBConnection.Port).To(Equal(15432))
			Expect(config.Kafka.Source.Brokers).To(Equal("localhost:9092"))
			Expect(config.Kafka.Source.Topic).To(Equal("test"))
			Expect(config.Kafka.Input.Option.Columns).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
			Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
			Expect(config.Kafka.Input.ErrorLimit).To(Equal("25"))
			Expect(config.Kafka.Output.Table).To(Equal("tbl_1_column_text"))
			Expect(config.Kafka.Commit.MaxRow).To(Equal(int64(1000)))
			Expect(config.Kafka.Commit.Interval).To(Equal(int64(200)))

			//Check kafka properties
			checkKafkaProperty(config.Kafka.Properties)
			//Use default value
			Expect(config.Kafka.Output.Schema).To(Equal("public"))
			Expect(len(config.Kafka.Output.Mapping)).To(Equal(0))
			Expect(config.Kafka.Metadata.Schema).To(Equal("public"))
			Expect(config.Kafka.Input.LocalHostname).To(Equal(hostname))
			Expect(config.Kafka.Input.LocalPort).To(Equal(DefaultLocalPort))
			Expect(config.Kafka.Poll.BatchSize).To(Equal(DefaultBatchSize))
			Expect(config.Kafka.Poll.Timeout).To(Equal(int64(200))) //DefaultLocalPort is 1000, is more than 200
			//check batch task
			Expect(config.Kafka.Task.BatchSQL).To(Equal(""))
			Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(0)))
		})
	})

	It("config file missing required fields", func() {
		configFile := getConfigPath("config_test_missing_host_field.yml")
		errorMsg := "missing Host"
		config, err := ParseConfig(configFile)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file have extra keys", func() {
		configFile := getConfigPath("config_test_extra_field.yml")
		errorMsg := "yaml: unmarshal errors:\n  line 5: field EXTRA_FIELD not found in type kafkaconfig.ConfigV1"
		config, err := ParseConfig(configFile)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file have duplicate keys", func() {
		configFile := getConfigPath("config_test_duplicate_field.yml")
		errorMsg := "unmarshal errors:\n  line 5: field USER already set in type kafkaconfig.ConfigV1"
		config, err := ParseConfig(configFile)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	Describe("Int value unmarshal failed", func() {
		errorMsg := "yaml: unmarshal errors"
		It("config file has invalid local port", func() {
			configFile := getConfigPath("config_test_invalid_local_port.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid KafkaPollBatchSize", func() {
			configFile := getConfigPath("config_test_invalid_batchsize.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid max row", func() {
			configFile := getConfigPath("config_test_invalid_max_row.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid max interval", func() {
			configFile := getConfigPath("config_test_invalid_interval.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid KafkaPollTimeout", func() {
			configFile := getConfigPath("config_test_invalid_timeout.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file specify overflowed integer for interval", func() {
			configFile := getConfigPath("config_test_commit_interval_overflow.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})
		It("Task batch interval is less than 0", func() {
			configFile := getConfigPath("config_test_task_interval_incorrect.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

	})

	It("config file using lowercase in config key", func() {
		configFile := getConfigPath("config_test_using_lowercase.yml")
		errorMsg := "field brokers not found in type"
		config, err := ParseConfig(configFile)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file with specific target schame and staging schema", func() {
		configFile := getConfigPath("config_test_schema.yml")
		config, err := ParseConfig(configFile)
		Expect(err).To(BeNil())
		Expect(config.Kafka.Output.Schema).To(Equal("target_schema"))
		Expect(config.Kafka.Metadata.Schema).To(Equal("staging_schema"))
	})

	Describe("config file with delimiter format", func() {

		It("correct delimiter config in lower case", func() {
			configFile := getConfigPath("config_test_delimited_lower.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.Option.DelimitedOption.Delimiter).To(Equal("xxx"))
		})

		It("correct delimiter config in upper case", func() {
			configFile := getConfigPath("config_test_delimited_upper.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.Option.DelimitedOption.Delimiter).To(Equal("ttt"))
		})

		It("correct delimiter config in mix case", func() {
			configFile := getConfigPath("config_test_delimited_mix.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.Option.DelimitedOption.Delimiter).To(Equal("mmm"))
		})

	})

	Describe("config file with avro format", func() {
		It("avro format with schema url", func() {
			configFile := getConfigPath("config_test_avro_formatter.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("AVRO"))
			Expect(config.Kafka.Input.Option.AvroOption.SchemaURL).To(Equal("http://localhost:8081"))
		})

		It("avro format without schema url", func() {
			configFile := getConfigPath("config_test_avro_formatter_without_schema.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("AVRO"))
			Expect(config.Kafka.Input.Option.AvroOption.SchemaURL).To(Equal(""))
		})

	})

	Describe("config file with custom format", func() {
		It("custom format", func() {
			configFile := getConfigPath("config_test_custom_formatter.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Input.Option.Format).To(Equal("CUSTOM"))
			Expect(config.Kafka.Input.Option.CustomOption.Name).To(Equal("testfunc"))
			Expect(config.Kafka.Input.Option.CustomOption.ParamStr).To(Equal("a='1'"))
		})
	})

	Describe("config file with encryption", func() {
		It("Encryption config", func() {
			configFile := getConfigPath("config_test_encryption.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Source.Encryption).To(BeTrue())
		})
	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			configFile := getConfigPath("config_test_task.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(5)))
			Expect(config.Kafka.Source.Encryption).To(BeFalse())
		})
	})
})
