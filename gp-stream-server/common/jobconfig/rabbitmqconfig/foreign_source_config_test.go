package rabbitmqconfig

import (
	"fmt"
	"os"
	"path"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func readConfig(configFile string) []byte {
	fullpath := path.Join("config", configFile)
	data, err := os.ReadFile(fullpath)
	if err != nil {
		Fail(err.Error())
	}
	return data
}

var _ = Describe("config test", func() {
	It("invalid version", func() {
		data := readConfig("config_test_rabbitmq_invalid_version.yml")
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	Context("invalid csv options", func() {
		It("invalid csv newline option", func() {
			data := readConfig("config_test_rabbitmq_v2_data_invalid_csv_option_newline.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'NewLine'"))
		})

		It("invalid csv header option", func() {
			data := readConfig("config_test_rabbitmq_v2_data_invalid_csv_option_header.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'Header'"))
		})
	})
	It("illegal version", func() {
		data := readConfig("config_test_rabbitmq_illegal_version.yml")
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	It("config file of illegal format", func() {
		data := readConfig("config_test_rabbitmq_illegal_format.yml")
		errorMsg := "Failed to parse config file"
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err.Error()).To(ContainSubstring(errorMsg))
	})

	Context("GetConfigKey", func() {
		var (
			db     string
			schema string
			table  string
			stream string
		)

		var fakeConfig = func() *ForeignSourceJobConfig {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = db
			cfg.Metadata.Schema = schema
			output := shared.ConfigGreenplumOutput{
				Table: table,
			}
			cfg.Output = &output
			cfg.Source.Stream = stream
			return cfg
		}

		BeforeEach(func() {
			db = "fake_db"
			schema = "fake_schema"
			table = "fake_table"
			stream = "take_topic"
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

	Context("GetConfigKey for multiple outputs", func() {
		var (
			db     string
			schema string
			table  string
			table2 string
			stream string
		)

		var fakeConfig = func() *ForeignSourceJobConfig {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = db
			cfg.Metadata.Schema = schema
			outputs := make([]*shared.ConfigGreenplumOutput, 0)
			output := &shared.ConfigGreenplumOutput{
				Table: table,
			}
			outputs = append(outputs, output)
			output = &shared.ConfigGreenplumOutput{
				Table: table2,
			}
			outputs = append(outputs, output)
			cfg.Outputs = outputs
			cfg.Source.Stream = stream
			return cfg
		}

		BeforeEach(func() {
			db = "fake_db"
			schema = "fake_schema"
			table = "fake_table"
			table2 = "fake_table2"
			stream = "take_topic"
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
		It("get config keys", func() {
			cfg1 := fakeConfig()
			keys := cfg1.GetConfigKeys()
			key := cfg1.GetConfigKey()
			Expect(len(keys)).To(Equal(2))
			Expect(keys[0]).NotTo(Equal(key))
			Expect(keys[1]).NotTo(Equal(key))
		})
		It("get config key by id", func() {
			cfg1 := fakeConfig()
			keys := cfg1.GetConfigKeys()
			key0 := cfg1.GetConfigKeyByID(0)
			key1 := cfg1.GetConfigKeyByID(1)

			Expect(len(keys)).To(Equal(2))
			Expect(keys[0]).To(Equal(key0))
			Expect(keys[1]).To(Equal(key1))
		})
	})

	Context("ForeignSourceJobConfig GetFields", func() {
		It("GetRabbitMQOutputTable", func() {
			cfg := new(ForeignSourceJobConfig)
			table := "fake_table"
			output := shared.ConfigGreenplumOutput{
				Table: table,
			}
			cfg.Output = &output
			result := cfg.GetRabbitmqOutputTable()
			Expect(result).To(Equal(table))
		})
		It("GetRabbitMQOutputTables", func() {
			cfg := new(ForeignSourceJobConfig)
			table := "fake_table"
			table2 := "fake_table2"
			outputs := make([]*shared.ConfigGreenplumOutput, 0)
			output := &shared.ConfigGreenplumOutput{
				Table: table,
			}
			outputs = append(outputs, output)
			output = &shared.ConfigGreenplumOutput{
				Table: table2,
			}
			outputs = append(outputs, output)
			cfg.Outputs = outputs
			result := cfg.GetRabbitmqOutputTables()
			fmt.Printf("outputs: %v %v", *outputs[0], *outputs[1])
			Expect(len(result)).To(Equal(2))
			Expect(result[0]).To(Equal(table))
			Expect(result[1]).To(Equal(table2))
		})

		It("Get flat files", func() {
			data := readConfig("config_test_rabbitmq_mvp_config.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.GetErrLimit()).To(Equal("25"))
			Expect(config.GetStream()).To(Equal("test"))
			Expect(config.GetServer()).To(Equal("gpdmin:password@localhost:5552"))
			Expect(config.GetVirtualHost()).To(Equal("gpadmin"))
			Expect(config.GetMaxCount()).To(Equal(1000))
			Expect(config.GetIntervalMs()).To(Equal(200))
		})
	})

	Context("RabbitJobHistoryTableProvider GetHistoryTable", func() {
		It("rabbit job normal", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Stream = "fake_topic"
			dhtp := cfg.NewV132HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetRabbitmqOutputTable(), dhtp.GetHistoryTableKey()}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
		It("v132 restrict history table name", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Schema: "fake_schema",
				Table:  "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Stream = "fake_topic"
			dhtp := cfg.NewV132HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			historykey := cfg.RabbitJobHash(cfg.Output.Schema, cfg.GetRabbitmqOutputTable())
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetRabbitmqOutputTable(), historykey}, CommonDelimiter)
			Expect(result).To(Equal(expection))
			//GetHistoryTables
			tables := dhtp.GetHistoryTables()
			outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetRabbitmqOutputSchema(), cfg.GetRabbitmqOutputTable())
			Expect(len(tables)).To(Equal(1))
			Expect(tables[outputQuotedTable]).To(Equal(expection))
		})
	})

	Describe("validateConfig test", func() {
		Describe("validateRabbitMQConfigInput", func() {
			It("config file missing column name", func() {
				data := readConfig("config_test_rabbitmq_miss_column_name.yml")
				errorMsg := "NAME is missing for Input.Columns"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file missing column type", func() {
				data := readConfig("config_test_rabbitmq_miss_column_type.yml")
				errorMsg := "TYPE is missing for Input.Columns"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("there is no data field in config file", func() {
				data := readConfig("config_test_rabbitmq_no_data_field.yml")
				config, err := ParseConfig(data)
				Expect(err).NotTo(BeNil())
				Expect(config).To(BeNil())
			})
			It("config file have empty columns", func() {
				data := readConfig("config_test_rabbitmq_columns_empty.yml")
				config, err := ParseConfig(data)
				Expect(err.Error()).To(Equal("Columns definition for value is required in version 2"))
				Expect(config).To(BeNil())
			})
			It("config file have columns type", func() {
				data := readConfig("config_test_rabbitmq_columns_with_type.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Input.Data.GetColumns()).To(Equal([]shared.Column{
					{Name: "c1", Type: "BIGINT[]"},
					{Name: "c2", Type: "BIGINT"},
					{Name: "c3", Type: "decimal(0,5)"},
					{Name: "c4", Type: "decimal(0,5)[]"},
					{Name: "c5", Type: "CHAR"},
					{Name: "c6", Type: "CHAR[]"},
					{Name: "c7", Type: "CHAR(20)"},
					{Name: "c8", Type: "CHAR(20)[]"}}))
			})
			It("config file illegal READ_BUFFER", func() {
				data := readConfig("config_test_rabbitmq_illegal_read_buffer.yml")
				config, err := ParseConfig(data)
				Expect(err.Error()).To(Equal("READ_BUFFER can't be negative"))
				Expect(config).To(BeNil())
			})
		})
		Describe("validate rabbitmq config commit", func() {
			It("config file has invalid max row which is out of range", func() {
				data := readConfig("config_test_rabbitmq_max_row_out_of_range.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err).To(Equal(shared.ErrMaxCountOrIntervalInvalid))
			})
			It("config file has invalid max interval which is out of range", func() {
				data := readConfig("config_test_rabbitmq_min_interval_out_of_range.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err).To(Equal(shared.ErrMaxCountOrIntervalInvalid))
			})
			It("config file missing both interval and max_row", func() {
				data := readConfig("config_test_rabbitmq_without_commit.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(defaultIntervalMS)))
				Expect(config.Commit.MaxRow).To(Equal(int64(0)))
			})
			It("config file both interval and max_row are 0", func() {
				data := readConfig("config_test_rabbitmq_row_and_interval_zero.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(defaultIntervalMS)))
				Expect(config.Commit.MaxRow).To(Equal(int64(0)))
			})
			It("config file specify interval only", func() {
				data := readConfig("config_test_rabbitmq_commit_only_interval.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(200)))
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtLeast))
			})
			It("config file specify interval only", func() {
				data := readConfig("config_test_rabbitmq_commit_consistency.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtLeast))
				Expect(config.Properties["eof.when.idle"]).To(Equal("1500"))
			})
			It("config file with strong consistency", func() {
				data := readConfig("config_test_rabbitmq_commit_consistency_strong.yml")
				_, err := ParseConfig(data)
				Expect(err).To(HaveOccurred())
			})
		})
		Describe("validate delimiter", func() {
			It("incorrect delimiter config: miss delimiter", func() {
				data := readConfig("config_test_rabbitmq_mvp_format_err.yml")
				errorMsg := "DELIMITER formatter is not supported!"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
		})
		Describe("validate rabbitmq source", func() {
			It("config file fallback_offset is empty", func() {
				data := readConfig("config_test_rabbitmq_mvp_config.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Source.FallbackOffset).To(Equal(""))
			})
		})
	})
})
