package kafkaconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("config test v2", func() {
	It("value only, CSV allowed", func() {
		data := readConfig("config_test_v2_value_only.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.DBConnection.Database).To(Equal("testdb"))
		Expect(config.DBConnection.User).To(Equal("gpadmin"))
		Expect(config.DBConnection.Password).To(Equal("password"))
		Expect(config.DBConnection.Host).To(Equal("localhost"))
		Expect(config.DBConnection.Port).To(Equal(15432))
		Expect(config.Source.Brokers).To(Equal("localhost:9092"))
		Expect(config.Source.Topic).To(Equal("test"))
		Expect(config.Input.Option.Columns).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Input.Option.Format).To(Equal("CSV"))
		Expect(config.Input.ErrorLimit).To(Equal("25"))
		Expect(config.Output.Table).To(Equal("tbl_1_column_text"))
		Expect(config.Commit.MaxRow).To(Equal(int64(1000)))
		Expect(config.Commit.Interval).To(Equal(int64(200)))

		//Check kafka properties
		checkKafkaProperty(config.Properties)
		//Use default value
		Expect(config.Output.Schema).To(Equal("public"))
		Expect(len(config.Output.Mapping)).To(Equal(0))
		Expect(config.Metadata.Schema).To(Equal("public"))
		Expect(config.Poll.BatchSize).To(Equal(defaultPollBatchSizeSeed))
		Expect(config.Poll.Timeout).To(Equal(int64(200))) //DefaultLocalPort is 1000, is more than 200
		Expect(config.Input.Option.Format).To(Equal("CSV"))
		//check batch task
		Expect(config.Task.BatchSQL).To(Equal(""))
		Expect(config.Task.BatchInterval).To(Equal(uint64(0)))

		//check schedule default config
		Expect(config.Schedule.MaxRetries).To(Equal(0))
		Expect(config.Schedule.RetryInterval).To(Equal("5m"))
	})

	It("key only, CSV allowed", func() {
		data := readConfig("config_test_v2_key_only.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.Input.Option.Format).To(Equal("CSV"))
	})

	It("key value has CSV, CSV forbidden", func() {
		func() {
			data := readConfig("config_test_v2_key_value_both_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			data := readConfig("config_test_v2_key_value_key_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			data := readConfig("config_test_v2_key_value_value_csv.yml")
			errorMsg := "CSV is not supported when key and value are both speicified"
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
	})

	It("key and value are configured, both should have columns definition", func() {
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			data := readConfig("config_test_v2_key_value_key_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for value is required in version 2"
			data := readConfig("config_test_v2_key_value_value_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			data := readConfig("config_test_v2_key_value_both_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for value is required in version 2"
			data := readConfig("config_test_v2_value_only_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
		func() {
			errorMsg := "Columns definition for key is required in version 2"
			data := readConfig("config_test_v2_key_only_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()

	})

	It("key value has different format", func() {
		data := readConfig("config_test_v2_key_value.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		option := &config.Input.Option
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

	It("with meta correct", func() {
		data := readConfig("config_test_v2_with_meta.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.Input.Option.Meta.Format).To(Equal(shared.FormatJSON))
	})

	It("with meta correct", func() {
		data := readConfig("config_test_v2_with_meta_value.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.Input.Option.Meta.Format).To(Equal(shared.FormatJSON))
	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			data := readConfig("config_test_v2_task.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Task.BatchInterval).To(Equal(uint64(5)))
		})
	})

	Describe("config file with SCHEDULE", func() {
		It("Schedule config", func() {
			data := readConfig("config_test_v2_schedule.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Schedule.RetryInterval).To(Equal("30m"))
			Expect(config.Schedule.MaxRetries).To(Equal(int(5)))
		})
	})
})
