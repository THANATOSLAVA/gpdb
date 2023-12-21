package kafkaconfig

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var _ = Describe("config test", func() {
	It("invalid version", func() {
		data := readConfig("config_test_invalid_version.yml")
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	Context("invalid csv options", func() {
		It("invalid csv newline option", func() {
			data := readConfig("config_test_v2_key_invalid_csv_option_newline.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'NewLine'"))

			data = readConfig("config_test_v2_value_invalid_csv_option_newline.yml")
			config, err = ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'NewLine'"))
		})

		It("invalid csv header option", func() {
			data := readConfig("config_test_v2_key_invalid_csv_option_header.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'Header'"))

			data = readConfig("config_test_v2_value_invalid_csv_option_header.yml")
			config, err = ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(Equal("Invalid config parameter 'Header'"))
		})
	})
	It("illegal version", func() {
		data := readConfig("config_test_illegal_version.yml")
		config, err := ParseConfig(data)
		Expect(config).To(BeNil())
		Expect(err).NotTo(BeNil())
	})

	It("config file of illegal format", func() {
		data := readConfig("config_test_illegal_format.yml")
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
			topic  string
		)

		var fakeConfig = func() *ForeignSourceJobConfig {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = db
			cfg.Metadata.Schema = schema
			output := shared.ConfigGreenplumOutput{
				Table: table,
			}
			cfg.Output = &output
			cfg.Source.Topic = topic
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

	Context("GetConfigKey for multiple outputs", func() {
		var (
			db     string
			schema string
			table  string
			table2 string
			topic  string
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
			cfg.Source.Topic = topic
			return cfg
		}

		BeforeEach(func() {
			db = "fake_db"
			schema = "fake_schema"
			table = "fake_table"
			table2 = "fake_table2"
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
		It("GetKafkaOutputTable", func() {
			cfg := new(ForeignSourceJobConfig)
			table := "fake_table"
			output := shared.ConfigGreenplumOutput{
				Table: table,
			}
			cfg.Output = &output
			result := cfg.GetKafkaOutputTable()
			Expect(result).To(Equal(table))
		})
		It("GetKafkaOutputTables", func() {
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
			result := cfg.GetKafkaOutputTables()
			fmt.Printf("outputs: %v %v", *outputs[0], *outputs[1])
			Expect(len(result)).To(Equal(2))
			Expect(result[0]).To(Equal(table))
			Expect(result[1]).To(Equal(table2))
		})

		It("Get flat files", func() {
			data := readConfig("v2_all_fields.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.GetEncoding()).To(Equal("UTF8"))
			Expect(config.GetErrLimit()).To(Equal("25"))
			Expect(config.GetFilter()).To(Equal("a < 1"))
			Expect(config.GetOutputFilter()).To(Equal("a > 0"))
			Expect(config.GetTopic()).To(Equal("test"))
			Expect(config.GetBrokers()).To(Equal("localhost:9092"))
			Expect(config.GetPartitions()).To(Equal("(9, 2...6, 5, 1, 9)"))
			Expect(config.GetFallbackOffset()).To(Equal("earliest"))
			maps := map[string]string{
				"api.version.request":     "false",
				"broker.version.fallback": "0.8.2.1",
			}
			Expect(config.GetProperties()).To(Equal(maps))
			Expect(config.GetSaveFailingBatch()).To(BeTrue())
			Expect(config.GetRecoverFailingBatch()).To(BeTrue())
			Expect(config.GetConsistency()).To(Equal("strong"))
			Expect(config.GetMaxCount()).To(Equal(1000))
			Expect(config.GetIntervalMs()).To(Equal(200))
			Expect(config.GetIdleDurationMs()).To(Equal(-1))
			Expect(config.GetWindowSize()).To(Equal(5))
			Expect(config.GetWindowStatement()).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.GetPrepareStatement()).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.GetTeardownStatement()).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.GetRunningDuration()).To(Equal("1s"))
			Expect(config.GetAutoStopRestartInterval()).To(Equal("1s"))
			Expect(config.GetMaxRestartTimes()).To(Equal(5))
			Expect(config.GetQuitAtEOFAfter()).To(Equal("12:00:00"))
			Expect(config.GetAlertCommand()).To(Equal("/tmp/alert.sh"))
			Expect(config.GetAlertTimeout()).To(Equal("10s"))
			Expect(config.GetAlertWorkdir()).To(Equal("/home/gpadmin/"))
			Expect(config.GetReaderPollSize()).To(Equal(1000))
			Expect(config.GetTimeout()).To(Equal(200))
		})
	})

	Context("V126HistoryTableProvider GetHistoryTable", func() {
		It("normal", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV126HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), dhtp.GetHistoryTableKey()}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
		It("restrict history table name", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV126HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			hasher := md5.New()
			_, _ = hasher.Write([]byte(cfg.Metadata.Schema))
			_, _ = hasher.Write([]byte(cfg.GetKafkaOutputTable()))
			_, _ = hasher.Write([]byte(cfg.Source.Topic))
			historykey := hex.EncodeToString(hasher.Sum(nil))
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), historykey}, CommonDelimiter)
			Expect(result).To(Equal(expection))
			//GetHistoryTables
			tables := dhtp.GetHistoryTables()
			outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetKafkaOutputSchema(), cfg.GetKafkaOutputTable())
			Expect(len(tables)).To(Equal(1))
			Expect(tables[outputQuotedTable]).To(Equal(expection))
		})
	})
	Context("V130HistoryTableProvider GetHistoryTable", func() {
		It("v130 normal", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV130HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), dhtp.GetHistoryTableKey()}, CommonDelimiter)
			Expect(result).To(Equal(expection))
		})
		It("v130 restrict history table name", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV130HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			historykey := cfg.v130Hash(cfg.Metadata.Schema, cfg.GetKafkaOutputTable())
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), historykey}, CommonDelimiter)
			Expect(result).To(Equal(expection))
			//GetHistoryTables
			tables := dhtp.GetHistoryTables()
			outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetKafkaOutputSchema(), cfg.GetKafkaOutputTable())
			Expect(len(tables)).To(Equal(1))
			Expect(tables[outputQuotedTable]).To(Equal(expection))
		})
	})

	Context("V132HistoryTableProvider GetHistoryTable", func() {
		It("v132 normal", func() {
			cfg := new(ForeignSourceJobConfig)
			cfg.DBConnection.Database = "fake_db"
			cfg.Metadata.Schema = "fake_schema"
			output := shared.ConfigGreenplumOutput{
				Table: "fake_table",
			}
			cfg.Output = &output
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV132HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), dhtp.GetHistoryTableKey()}, CommonDelimiter)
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
			cfg.Source.Topic = "fake_topic"
			dhtp := cfg.NewV132HistoryTableProvider()
			result := dhtp.GetHistoryTable()
			historykey := cfg.v132hash(cfg.Output.Schema, cfg.GetKafkaOutputTable())
			expection := strings.Join([]string{HistoryTablePrefix, cfg.GetKafkaOutputTable(), historykey}, CommonDelimiter)
			Expect(result).To(Equal(expection))
			//GetHistoryTables
			tables := dhtp.GetHistoryTables()
			outputQuotedTable := db.GetQuotedSchemaTable(cfg.GetKafkaOutputSchema(), cfg.GetKafkaOutputTable())
			Expect(len(tables)).To(Equal(1))
			Expect(tables[outputQuotedTable]).To(Equal(expection))
		})
	})

	Context("JobID should use new hashing policy with output schema instead of meta schema", func() {
		It("meta schema is different from output schema", func() {
			data := readConfig("config_test_schema.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			schema := config.GetMetaSchema()
			table := config.GetKafkaOutputTable()
			Expect(config.v130Hash(schema, table)).NotTo(Equal(config.GetConfigKey()))
		})
		It("meta schema is same as output schema", func() {
			data := readConfig("config_test_schema.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			config.Metadata.Schema = config.Output.Schema
			schema := config.GetMetaSchema()
			table := config.GetKafkaOutputTable()
			Expect(config.v130Hash(schema, table)).To(Equal(config.GetConfigKey()))
		})
	})

	Describe("validateConfig test", func() {
		Describe("validateKafkaConfigInput", func() {
			It("config file missing column name", func() {
				data := readConfig("config_test_missing_column_name.yml")
				errorMsg := "NAME is missing for Input.Columns"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file missing column type", func() {
				data := readConfig("config_test_missing_column_type.yml")
				errorMsg := "TYPE is missing for Input.Columns"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
			It("config file have empty columns", func() {
				data := readConfig("config_test_columns_empty.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(len(config.Input.Value.GetColumns())).To(Equal(0))
			})

			It("config file have columns type", func() {
				data := readConfig("config_test_columns_with_type.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Input.Value.GetColumns()).To(Equal([]shared.Column{{Name: "c1", Type: "BIGINT[]"},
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
				data := readConfig("config_test_invalid_max_row_outof_range.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err).To(Equal(ErrMaxCountOrIntervalInvalid))
			})
			It("config file has invalid max interval which is out of range", func() {
				data := readConfig("config_test_invalid_interval_outof_range.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err).To(Equal(ErrMaxCountOrIntervalInvalid))
			})
			It("config file missing both interval and max_row", func() {
				data := readConfig("config_test_missing_commit.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(defaultIntervalMS)))
				Expect(config.Commit.MaxRow).To(Equal(int64(0)))
			})
			It("config file both interval and max_row are 0", func() {
				data := readConfig("config_test_commit_are_0.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(defaultIntervalMS)))
				Expect(config.Commit.MaxRow).To(Equal(int64(0)))
			})
			It("config file specify interval only", func() {
				data := readConfig("config_test_commit_interval_only.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Interval).To(Equal(int64(200)))
			})
			It("config file has negative idle duration other than -1", func() {
				data := readConfig("config_test_invalid_idle_duration.yml")
				_, err := ParseConfig(data)
				Expect(err).To(Equal(ErrInvalidIdleDuration))
			})
			It("config file default consistency is empty", func() {
				data := readConfig("config_test_v2_key_only.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyEmpty))
			})
			It("config file consistency is 'strong'", func() {
				data := readConfig("config_test_v2_consistent_at_least.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtLeast))
			})
			It("config file consistency is 'at-least'", func() {
				data := readConfig("config_test_v2_consistent_at_least.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtLeast))
			})
			It("config file consistency is 'at-most'", func() {
				data := readConfig("config_test_v2_consistent_at_most.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyAtMost))
			})
			It("config file consistency is 'none'", func() {
				data := readConfig("config_test_v2_consistent_none.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Commit.Consistency).To(Equal(shared.ConsistencyNone))
			})
			It("config file consistency is invalid", func() {
				data := readConfig("config_test_v2_consistent_invalid.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err).To(Equal(ErrConsistencyModeInvalid))
			})
		})
		Describe("validate delimiter", func() {
			It("incorrect delimiter config: miss delimiter", func() {
				data := readConfig("config_test_miss_delimiter.yml")
				errorMsg := "Delimited formatter need 'DELIMITER' config"
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(err.Error()).To(ContainSubstring(errorMsg))
			})
		})
		Describe("validate kafka source", func() {
			It("config file fallback_offset is empty", func() {
				data := readConfig("config_test_v2_key_only.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Source.FallbackOffset).To(Equal(""))
			})
			It("config file fallback_offset is invalid", func() {
				data := readConfig("config_test_v2_fallback_offset_invalid.yml")
				config, err := ParseConfig(data)
				Expect(config).To(BeNil())
				Expect(util.ErrMessageEqual(err, ErrFallbackOffsetInvalid)).To(BeTrue(), err.Error())
			})
			It("config file fallback_offset is earliest", func() {
				data := readConfig("config_test_v2_fallback_offset_earliest.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Source.FallbackOffset).To(Equal(FallbackEarliest))
			})
			It("config file fallback_offset is latest", func() {
				data := readConfig("config_test_v2_fallback_offset_latest.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(config.Source.FallbackOffset).To(Equal(FallbackLatest))
			})
		})
		Describe("unsupported operation", func() {
			It("unsupported", func() {
				data := readConfig("config_test_v2_key_only.yml")
				config, err := ParseConfig(data)
				Expect(err).To(BeNil())
				Expect(func() { config.GetGreenplumInputs() }).Should(PanicWith("unsupported by foreign source kafka job"))
			})
		})
	})
})
