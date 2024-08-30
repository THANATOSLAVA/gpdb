package kafkaconfig

import (
	"io"
	"os"
	"path"

	"github.com/pivotal/gp-stream-server/services"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

func readConfig(configFile string) []byte {
	fullpath := path.Join("config", configFile)
	data, err := os.ReadFile(fullpath)
	if err != nil {
		Fail(err.Error())
	}
	return data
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

var _ = Describe("config test", func() {

	Context("ForeignSourceJobConfig is correct", func() {
		It("parse correct yaml config file", func() {
			data := readConfig("config_test_simple_correct.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.DBConnection.Database).To(Equal("testdb"))
			Expect(config.DBConnection.User).To(Equal("gpadmin"))
			Expect(config.DBConnection.Password).To(Equal("password"))
			Expect(config.DBConnection.Host).To(Equal("localhost"))
			Expect(config.DBConnection.Port).To(Equal(15432))
			Expect(config.Source.Brokers).To(Equal("localhost:9092"))
			Expect(config.Source.Topic).To(Equal("test"))
			_, ok := config.Input.Value.(*shared.CSVSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(config.Input.Value.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))

			Expect(config.Input.Encoding).To(Equal("UTF8"))
			Expect(config.Input.ErrorLimit).To(Equal(shared.ErrorLimit("25")))
			Expect(config.GetKafkaOutputTable()).To(Equal("tbl_1_column_text"))
			Expect(config.Commit.MaxRow).To(Equal(int64(1000)))
			Expect(config.Commit.Interval).To(Equal(int64(200)))

			//Check kafka properties
			checkKafkaProperty(config.Properties)
			//Use default value
			Expect(config.Output.Schema).To(Equal("public"))
			Expect(len(config.Output.Mapping)).To(Equal(0))
			Expect(config.Metadata.Schema).To(Equal("public"))
			Expect(config.Poll.BatchSize).To(Equal(shared.DefaultPollBatchSizeSeed))
			Expect(config.Poll.Timeout).To(Equal(int64(200))) //DefaultLocalPort is 1000, is more than 200
			//check batch task
			Expect(config.Task.BatchSQL).To(Equal(""))
			Expect(config.Task.BatchInterval).To(Equal(uint64(0)))
		})
	})

	It("config file missing required fields", func() {
		data := readConfig("config_test_missing_host_field.yml")
		errorMsg := "missing Host"
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file have extra keys", func() {
		data := readConfig("config_test_extra_field.yml")
		errorMsg := "yaml: unmarshal errors:\n  line 5: field EXTRA_FIELD not found in type kafkaconfig.ConfigV1"
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file have duplicate keys", func() {
		data := readConfig("config_test_duplicate_field.yml")
		errorMsg := "unmarshal errors:\n  line 5: field USER already set in type kafkaconfig.ConfigV1"
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	Describe("Int value unmarshal failed", func() {
		errorMsg := "yaml: unmarshal errors"
		It("config file has invalid KafkaPollBatchSize", func() {
			data := readConfig("config_test_invalid_batchsize.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid max row", func() {
			data := readConfig("config_test_invalid_max_row.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid max interval", func() {
			data := readConfig("config_test_invalid_interval.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file has invalid KafkaPollTimeout", func() {
			data := readConfig("config_test_invalid_timeout.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

		It("config file specify overflowed integer for interval", func() {
			data := readConfig("config_test_commit_interval_overflow.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})
		It("Task batch interval is less than 0", func() {
			data := readConfig("config_test_task_interval_incorrect.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		})

	})

	It("config file using lowercase in config key", func() {
		data := readConfig("config_test_using_lowercase.yml")
		errorMsg := "field brokers not found in type"
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("config file with specific target schema and staging schema", func() {
		data := readConfig("config_test_schema.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		Expect(config.Output.Schema).To(Equal("target_schema"))
		Expect(config.Metadata.Schema).To(Equal("staging_schema"))
	})

	It("Print warning message for config v1", func() {
		data := readConfig("config_test_simple_correct.yml")
		logger, ok := gpss.Glogger.(*services.RotatableLogger)
		Expect(ok).To(BeTrue())
		logOut := logger.Out
		r, w, _ := os.Pipe()
		logger.SetOutput(w)
		_, err := ParseConfig(data)
		Expect(err).To(BeNil())
		w.Close()
		out, _ := io.ReadAll(r)
		logger.SetOutput(logOut)
		Expect(string(out)).To(ContainSubstring(warningConfigV1Deprecated))
	})

	Describe("config file with delimiter format", func() {

		It("correct delimiter config in lower case", func() {
			data := readConfig("config_test_delimited_lower.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			deli, ok := config.Input.Value.(*shared.DelimitedSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(deli.Delimiter).To(Equal("xxx"))
		})

		It("correct delimiter config in upper case", func() {
			data := readConfig("config_test_delimited_upper.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			deli, ok := config.Input.Value.(*shared.DelimitedSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(deli.Delimiter).To(Equal("ttt"))
		})

		It("correct delimiter config in mix case", func() {
			data := readConfig("config_test_delimited_mix.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			deli, ok := config.Input.Value.(*shared.DelimitedSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(deli.Delimiter).To(Equal("mmm"))
		})

	})

	Describe("config file with avro format", func() {
		It("avro format with schema url", func() {
			data := readConfig("config_test_avro_formatter.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			avro, ok := config.Input.Value.(*shared.AvroSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(avro.SchemaURL).To(Equal("http://gpadmin:changeme@localhost:8081"))
			Expect(avro.BytesToBase64).To(BeFalse())
		})

		It("avro format without schema url", func() {
			data := readConfig("config_test_avro_formatter_without_schema.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			avro, ok := config.Input.Value.(*shared.AvroSourceDataFormat)
			Expect(ok).To(BeTrue())
			Expect(avro.SchemaURL).To(Equal(""))
		})

	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			data := readConfig("config_test_task.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Task.BatchInterval).To(Equal(uint64(5)))
		})
	})

	Describe("config file with schedule", func() {
		It("ForeignSourceJobConfig with schedule is not supported for v1", func() {
			data := readConfig("config_test_v1_schedule.yml")
			config, err := ParseConfig(data)
			Expect(err).NotTo(BeNil())
			Expect(config).To(BeNil())
		})
	})
})
