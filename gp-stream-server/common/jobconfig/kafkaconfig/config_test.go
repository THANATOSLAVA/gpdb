package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"strings"

	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var _ = Describe("config test", func() {
	It("parse non exist yaml config file", func() {
		configFile := "non_exist"
		errorMsg := fmt.Sprintf("Failed to read config file \"%s\": open %s: no such file or directory", configFile, configFile)
		config, err := ParseConfig("non_exist")
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	It("invalid version", func() {
		path := getConfigPath("config_test_invalid_version.yml")
		config, err := ParseConfig(path)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	It("illegal version", func() {
		path := getConfigPath("config_test_illegal_version.yml")
		config, err := ParseConfig(path)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	It("config file of illegal format", func() {
		configFile := getConfigPath("config_test_illegal_format.yml")
		errorMsg := "Failed to parse config file"
		config, err := ParseConfig(configFile)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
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
			cfg.DBConnection.Database = db
			cfg.Kafka.Metadata.Schema = schema
			cfg.Kafka.Output.Table = table
			cfg.Kafka.Source.Topic = topic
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
			Expect(cfg1.GetConfigKey()).To(Equal(cfg2.GetConfigKey()))
		})

		It("different database", func() {
			cfg1 := fakeConfig()
			db = "another_fake_db"
			cfg2 := fakeConfig()
			Expect(cfg1.GetConfigKey()).NotTo(Equal(cfg2.GetConfigKey()))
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
		It("normal", func() {

			cfg := new(Config)
			cfg.DBConnection.Database = "fake_db"
			cfg.Kafka.Metadata.Schema = "fake_schema"
			cfg.Kafka.Output.Table = "fake_table"
			cfg.Kafka.Source.Topic = "fake_topic"
			dhtp := cfg.NewDefaultHistoryTableProvider()
			result := dhtp.GetHistoryTable()
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), dhtp.GetHistoryTableKey()}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
		It("restrict history table name", func() {
			cfg := new(Config)
			cfg.DBConnection.Database = "fake_db"
			cfg.Kafka.Metadata.Schema = "fake_schema"
			cfg.Kafka.Output.Table = "fake_table"
			cfg.Kafka.Source.Topic = "fake_topic"
			dhtp := cfg.NewDefaultHistoryTableProvider()
			result := dhtp.GetHistoryTable()
			hasher := md5.New()
			hasher.Write([]byte(cfg.Kafka.Metadata.Schema))
			hasher.Write([]byte(cfg.Kafka.Output.Table))
			hasher.Write([]byte(cfg.Kafka.Source.Topic))
			historykey := hex.EncodeToString(hasher.Sum(nil))
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), historykey}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
	})
	Describe("validateConfig test", func() {
		Describe("validateKafkaConfigInput", func() {
			It("config file missing column name", func() {
				configFile := getConfigPath("config_test_missing_column_name.yml")
				errorMsg := "NAME is missing for Kafka.Input.Columns"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file missing column type", func() {
				configFile := getConfigPath("config_test_missing_column_type.yml")
				errorMsg := "TYPE is missing for Kafka.Input.Columns"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file has invalid local port which is larger than 65536", func() {
				configFile := getConfigPath("config_test_invalid_local_port_outof_range.yml")
				errorMsg := "Invalid config parameter 'Kafka.Input.LocalPort'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file have empty columns", func() {
				configFile := getConfigPath("config_test_columns_empty.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(len(config.Kafka.Input.Option.Columns)).To(Equal(0))
			})

			It("config file have columns type", func() {
				configFile := getConfigPath("config_test_columns_with_type.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(config.Kafka.Input.Option.Columns).To(Equal([]shared.Column{{Name: "c1", Type: "BIGINT[]"},
					{Name: "c2", Type: "BIGINT"},
					{Name: "c3", Type: "decimal(0,5)"},
					{Name: "c4", Type: "decimal(0,5)[]"},
					{Name: "c5", Type: "CHAR"},
					{Name: "c6", Type: "CHAR[]"},
					{Name: "c7", Type: "CHAR(20)"},
					{Name: "c8", Type: "CHAR(20)[]"}}))
			})
		})
		Describe("validateKafkaConfigCommit", func() {
			It("config file has invalid max row which is out of range", func() {
				configFile := getConfigPath("config_test_invalid_max_row_outof_range.yml")
				errorMsg := "Invalid config parameter 'Kafka.Commit.Max_row'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file has invalid max interval which is out of range", func() {
				configFile := getConfigPath("config_test_invalid_interval_outof_range.yml")
				errorMsg := "Invalid config parameter 'Kafka.Commit.Interval'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file missing both interval and max_row", func() {
				configFile := getConfigPath("config_test_missing_commit.yml")
				errorMsg := "Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file both interval and max_row are 0", func() {
				configFile := getConfigPath("config_test_commit_are_0.yml")
				errorMsg := "Must specify non-zero value for at least one of 'Kafka.Commit.Max_row' and 'Kafka.Commit.Interval'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file specify interval only", func() {
				configFile := getConfigPath("config_test_commit_interval_only.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(config.Kafka.Commit.Interval).To(Equal(int64(200)))
			})
		})
		Describe("validateConfigPoll", func() {
			It("config file has invalid KafkaPollBatchSize which is outof range", func() {
				configFile := getConfigPath("config_test_invalid_batchsize_outof_range.yml")
				errorMsg := "Invalid config parameter 'Kafka.Poll.BatchSize'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file has invalid KafkaPollTimeout which is outof range", func() {
				configFile := getConfigPath("config_test_invalid_timeout_outof_range.yml")
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(util.ErrMessageEqual(err, errPollTimeout)).To(BeTrue())
			})
			It("config file max_row is smaller than batchsize", func() {
				configFile := getConfigPath("config_test_max_row_smaller_than_batchsize.yml")
				errorMsg := "'Kafka.Poll.BatchSize' is bigger than 'Kafka.Commit.Max_row'"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file timeout is larger than interval, interval >= 100", func() {
				configFile := getConfigPath("config_test_timeout_larger_than_interval.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(config.Kafka.Poll.Timeout).To(Equal(config.Kafka.Commit.Interval))
			})
			It("config file timeout is larger than interval, interval = 0", func() {
				configFile := getConfigPath("config_test_timeout_larger_than_interval_and_interval_is_0.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(config.Kafka.Poll.Timeout).NotTo(Equal(config.Kafka.Commit.Interval))
			})
			It("config file timeout is larger than interval, 0 < interval < 100", func() {
				configFile := getConfigPath("config_test_timeout_larger_than_interval_and_interval_is_10.yml")
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(util.ErrMessageEqual(err, errPollTimeout)).To(BeTrue())
			})
		})
		Describe("validate delimiter", func() {
			It("incorrect delimiter config: miss delimiter", func() {
				configFile := getConfigPath("config_test_miss_delimiter.yml")
				errorMsg := "Delimited formatter need 'DELIMITER' config"
				config, err := ParseConfig(configFile)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("Other formatter without delimite", func() {
				configFile := getConfigPath("config_test_other_formatter.yml")
				config, err := ParseConfig(configFile)
				Expect(err).To(BeNil())
				Expect(config.Kafka.Input.Option.Format).To(Equal("DELIMI"))
				Expect(config.Kafka.Input.Option.DelimitedOption.Delimiter).To(Equal(""))
			})
		})

	})

})
