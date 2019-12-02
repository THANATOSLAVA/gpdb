package kafkaconfig

import (
	"os"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("config test v2", func() {
	It("value only, CSV allowed", func() {
		hostname, _ := os.Hostname()
		configFile := getConfigPath("config_test_v2_value_only.yml")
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
		Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
		//check batch task
		Expect(config.Kafka.Task.BatchSQL).To(Equal(""))
		Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(0)))
	})

	It("key only, CSV allowed", func() {
		configFile := getConfigPath("config_test_v2_key_only.yml")
		config, err := ParseConfig(configFile)
		Expect(err).To(BeNil())
		Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
	})

	It("key value has CSV, CSV forbidden", func() {
		func() {
			configFile := getConfigPath("config_test_v2_key_value_both_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			configFile := getConfigPath("config_test_v2_key_value_key_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			configFile := getConfigPath("config_test_v2_key_value_value_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
	})

	It("key and value are configured, both should have columns definition", func() {
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			configFile := getConfigPath("config_test_v2_key_value_key_no_column.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for value is required in version 2"
			configFile := getConfigPath("config_test_v2_key_value_value_no_column.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			configFile := getConfigPath("config_test_v2_key_value_both_no_column.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for value is required in version 2"
			configFile := getConfigPath("config_test_v2_value_only_no_column.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			configFile := getConfigPath("config_test_v2_key_only_no_column.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()

	})

	It("key value has different format", func() {
		configFile := getConfigPath("config_test_v2_key_value.yml")
		config, err := ParseConfig(configFile)
		Expect(err).To(BeNil())
		option := &config.Kafka.Input.Option
		Expect(option.Format).To(Equal("KEYVALUE"))
		Expect(option.Location).To(Equal(DataLocationKeyValue))

		key := option.KeyValueOption.KeyOption
		Expect(key != nil)
		Expect(key.Format).To(Equal("JSON"))
		Expect(key.Location).To(Equal(DataLocationKey))

		value := option.KeyValueOption.ValueOption
		Expect(value != nil)
		Expect(value.Format).To(Equal("DELIMITED"))
		Expect(value.Location).To(Equal(DataLocationValue))
	})

	Describe("config file with encryption", func() {
		It("Encryption config", func() {
			configFile := getConfigPath("config_test_v2_encryption.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Source.Encryption).To(BeFalse())
		})
	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			configFile := getConfigPath("config_test_v2_task.yml")
			config, err := ParseConfig(configFile)
			Expect(err).To(BeNil())
			Expect(config.Kafka.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Kafka.Source.Encryption).To(BeTrue())
			Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(5)))
		})
	})
})
