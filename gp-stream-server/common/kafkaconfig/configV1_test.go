package kafkaconfig

import (
	"fmt"
	"io/ioutil"
	"os"
	"path"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pkg/errors"
)

func getConfigPath(configFile string) string {
	return path.Join("config", configFile)
}

func ParseConfigV1FromFile(configFile string) *ConfigV1 {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		gplog.Fatal(errors.Errorf("Failed to read config file \"%s\": %v", configFile, err), "")
	}
	cfg := ParseConfigV1(data)
	validateConfig(BuildConfigFromV1(cfg))
	return cfg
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
	It("parse correct yaml config file", func() {
		hostname, _ := os.Hostname()
		configFile := getConfigPath("config_test_simple_correct.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(config.Database).To(Equal("testdb"))
		Expect(config.User).To(Equal("gpadmin"))
		Expect(*config.Password).To(Equal("password"))
		Expect(config.Host).To(Equal("localhost"))
		Expect(config.Port).To(Equal(15432))
		Expect(config.Kafka.Input.Source.Brokers).To(Equal("localhost:9092"))
		Expect(config.Kafka.Input.Source.Topic).To(Equal("test"))
		Expect(config.Kafka.Input.Columns).To(Equal([]Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Kafka.Input.Format).To(Equal("CSV"))
		Expect(config.Kafka.Input.ErrorLimit).To(Equal("25"))
		Expect(config.Kafka.Output.Table).To(Equal("tbl_1_column_text"))
		Expect(config.Kafka.Commit.MaxRow).To(Equal("1000"))
		Expect(config.Kafka.Commit.Interval).To(Equal("200"))

		//Check kafka properties
		checkKafkaProperty(config.Kafka.Properties)
		//Use default value
		Expect(config.Kafka.Output.Schema).To(Equal("public"))
		Expect(len(config.Kafka.Output.Mapping)).To(Equal(0))
		Expect(config.Kafka.Metadata.Schema).To(Equal("public"))
		Expect(config.Kafka.Input.LocalHostname).To(Equal(hostname))
		Expect(config.Kafka.Input.LocalPort).To(Equal("8080"))
		Expect(config.Kafka.Poll.BatchSize).To(Equal("200"))
		Expect(config.Kafka.Poll.Timeout).To(Equal("1000"))
	})

	It("build config from v1", func() {
		hostname, _ := os.Hostname()
		configFile := getConfigPath("config_test_simple_correct.yml")
		config := ParseConfig(configFile)
		Expect(config.Database).To(Equal("testdb"))
		Expect(config.User).To(Equal("gpadmin"))
		Expect(config.Password).To(Equal("password"))
		Expect(config.Host).To(Equal("localhost"))
		Expect(config.Port).To(Equal(15432))
		Expect(config.Kafka.Input.Source.Brokers).To(Equal("localhost:9092"))
		Expect(config.Kafka.Input.Source.Topic).To(Equal("test"))
		Expect(config.Kafka.Input.Option.Columns).To(Equal([]Column{{Name: "c1", Type: "int"}, {Name: "c2", Type: "int"}}))
		Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
		Expect(config.Kafka.Input.ErrorLimit).To(Equal("25"))
		Expect(config.Kafka.Output.Table).To(Equal("tbl_1_column_text"))
		Expect(config.Kafka.Commit.MaxRow).To(Equal("1000"))
		Expect(config.Kafka.Commit.Interval).To(Equal("200"))

		//Check kafka properties
		checkKafkaProperty(config.Kafka.Properties)
		//Use default value
		Expect(config.Kafka.Output.Schema).To(Equal("public"))
		Expect(len(config.Kafka.Output.Mapping)).To(Equal(0))
		Expect(config.Kafka.Metadata.Schema).To(Equal("public"))
		Expect(config.Kafka.Input.LocalHostname).To(Equal(hostname))
		Expect(config.Kafka.Input.LocalPort).To(Equal("8080"))
		Expect(config.Kafka.Poll.BatchSize).To(Equal("200"))
	})

	It("config file does not exist", func() {
		configFile := "config_file_doesnot_exist.yml"
		errorMsg := fmt.Sprintf("Failed to read config file \"%s\": open %s: no such file or directory", configFile, configFile)

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file of illegal format", func() {
		configFile := getConfigPath("config_test_illegal_format.yml")
		errorMsg := "Failed to parse config file: yaml: line 2: mapping values are not allowed in this context"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file missing required fields", func() {
		configFile := getConfigPath("config_test_missing_host_field.yml")
		defer testhelper.ShouldPanicWithMessage(`Failed to parse config file: missing Host`)
		ParseConfigV1FromFile(configFile)
	})

	It("config file have extra keys", func() {
		configFile := getConfigPath("config_test_extra_field.yml")
		errorMsg := "Failed to parse config file: yaml: unmarshal errors:\n  line 5: field EXTRA_FIELD not found in type kafkaconfig.ConfigV1"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file have duplicate keys", func() {
		configFile := getConfigPath("config_test_duplicate_field.yml")
		errorMsg := "Failed to parse config file: yaml: unmarshal errors:\n  line 5: field USER already set in type kafkaconfig.ConfigV1"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file have empty columns", func() {
		configFile := getConfigPath("config_test_columns_empty.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(len(config.Kafka.Input.Columns)).To(Equal(0))
	})

	It("config file missing column name", func() {
		configFile := getConfigPath("config_test_missing_column_name.yml")
		errorMsg := "NAME is missing for Kafka.Input.Columns"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file missing column type", func() {
		configFile := getConfigPath("config_test_missing_column_type.yml")
		errorMsg := "TYPE is missing for Kafka.Input.Columns"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file have columns type", func() {
		configFile := getConfigPath("config_test_columns_with_type.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(config.Kafka.Input.Columns).To(Equal([]Column{{Name: "c1", Type: "BIGINT[]"},
			{Name: "c2", Type: "BIGINT"},
			{Name: "c3", Type: "decimal(0,5)"},
			{Name: "c4", Type: "decimal(0,5)[]"},
			{Name: "c5", Type: "CHAR"},
			{Name: "c6", Type: "CHAR[]"},
			{Name: "c7", Type: "CHAR(20)"},
			{Name: "c8", Type: "CHAR(20)[]"}}))
	})

	It("config file has invalid local port", func() {
		configFile := getConfigPath("config_test_invalid_local_port.yml")
		errorMsg := "Invalid config parameter 'Kafka.Input.LocalPort'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file has invalid KafkaPollBatchSize", func() {
		configFile := getConfigPath("config_test_invalid_batchsize.yml")
		errorMsg := "Invalid config parameter 'Kafka.Poll.BatchSize'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file has invalid max row", func() {
		configFile := getConfigPath("config_test_invalid_max_row.yml")
		errorMsg := "Invalid config parameter 'Kafka.Commit.Max_row'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file has invalid max interval", func() {
		configFile := getConfigPath("config_test_invalid_max_interval.yml")
		errorMsg := "Invalid config parameter 'Kafka.Commit.Interval'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file missing both interval and max_row", func() {
		configFile := getConfigPath("config_test_missing_commit.yml")
		errorMsg := "Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file max_row is smaller than batchsize", func() {
		configFile := getConfigPath("config_test_max_row_smaller_than_batchsize.yml")
		errorMsg := "'Kafka.Poll.BatchSize' is bigger than 'Kafka.Commit.Max_row'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file both interval and max_row are 0", func() {
		configFile := getConfigPath("config_test_commit_are_0.yml")
		errorMsg := "Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file specify max_row only", func() {
		configFile := getConfigPath("config_test_commit_max_row_only.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(config.Kafka.Commit.MaxRow).To(Equal("1000"))
	})

	It("config file specify interval only", func() {
		configFile := getConfigPath("config_test_commit_interval_only.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(config.Kafka.Commit.Interval).To(Equal("200"))
	})

	It("config file specify overflowed integer for interval", func() {
		configFile := getConfigPath("config_test_commit_interval_overflow.yml")
		errorMsg := "Invalid config parameter 'Kafka.Commit.Interval'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file specify invalid interval", func() {
		configFile := getConfigPath("config_test_commit_interval_invalid.yml")
		errorMsg := "Invalid config parameter 'Kafka.Commit.Interval'"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file using lowercase in config key", func() {
		configFile := getConfigPath("config_test_using_lowercase.yml")
		errorMsg := "field brokers not found in type"

		defer testhelper.ShouldPanicWithMessage(errorMsg)
		ParseConfigV1FromFile(configFile)
	})

	It("config file with specific target schame and staging schema", func() {
		configFile := getConfigPath("config_test_schema.yml")
		config := ParseConfigV1FromFile(configFile)
		Expect(config.Kafka.Output.Schema).To(Equal("target_schema"))
		Expect(config.Kafka.Metadata.Schema).To(Equal("staging_schema"))
	})

	Describe("config file with delimiter format", func() {

		It("correct delimiter config in lower case", func() {
			configFile := getConfigPath("config_test_delimited_lower.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.DelimitedOption.Delimiter).To(Equal("xxx"))
		})

		It("correct delimiter config in upper case", func() {
			configFile := getConfigPath("config_test_delimited_upper.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.DelimitedOption.Delimiter).To(Equal("ttt"))
		})

		It("correct delimiter config in mix case", func() {
			configFile := getConfigPath("config_test_delimited_mix.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("DELIMITED"))
			Expect(config.Kafka.Input.DelimitedOption.Delimiter).To(Equal("mmm"))
		})

		It("incorrect delimiter config: miss delimiter", func() {
			configFile := getConfigPath("config_test_miss_delimiter.yml")
			errorMsg := "Delimited formatter need 'DELIMITER' config"
			defer testhelper.ShouldPanicWithMessage(errorMsg)
			ParseConfigV1FromFile(configFile)
		})

		It("Other formatter without delimite", func() {
			configFile := getConfigPath("config_test_other_formatter.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("DELIMI"))
			Expect(config.Kafka.Input.DelimitedOption.Delimiter).To(Equal(""))
		})

	})

	Describe("config file with avro format", func() {

		It("avro format with schema url", func() {
			configFile := getConfigPath("config_test_avro_formatter.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("AVRO"))
			Expect(config.Kafka.Input.AvroOption.SchemaURL).To(Equal("http://localhost:8081"))
		})

		It("avro format without schema url", func() {
			configFile := getConfigPath("config_test_avro_formatter_without_schema.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("AVRO"))
			Expect(config.Kafka.Input.AvroOption.SchemaURL).To(Equal(""))
		})

	})

	Describe("config file with custom format", func() {
		It("custom format", func() {
			configFile := getConfigPath("config_test_custom_formatter.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Format).To(Equal("CUSTOM"))
			Expect(config.Kafka.Input.CustomOption.Name).To(Equal("testfunc"))
			Expect(config.Kafka.Input.CustomOption.ParamStr).To(Equal("a='1'"))
		})
	})

	Describe("config file with encryption", func() {
		It("Encryption config", func() {
			configFile := getConfigPath("config_test_encryption.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Input.Source.Encryption).To(BeTrue())
		})
	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			configFile := getConfigPath("config_test_task.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(5)))
			Expect(config.Kafka.Input.Source.Encryption).To(BeFalse())
		})

		It("Task is empty", func() {
			configFile := getConfigPath("config_test_encryption.yml")
			config := ParseConfigV1FromFile(configFile)
			Expect(config.Kafka.Task.BatchSQL).To(Equal(""))
			Expect(config.Kafka.Task.BatchInterval).To(Equal(uint64(0)))
		})
	})
})
