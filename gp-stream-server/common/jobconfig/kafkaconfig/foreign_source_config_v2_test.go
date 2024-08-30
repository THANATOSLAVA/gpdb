package kafkaconfig

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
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

		//check schedule default config
		Expect(config.Schedule.MaxRetries).To(Equal(0))
		Expect(config.Schedule.RetryInterval).To(Equal(""))

		Expect(config.Alert.Command).To(Equal("/tmp/alert.sh"))
		Expect(config.Alert.Workdir).To(Equal("/home/gpadmin/"))
	})

	It("key only, CSV allowed", func() {
		data := readConfig("config_test_v2_key_only.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Key.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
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

	It("header are configured, both should have columns definition", func() {
		func() {
			errorMsg := "Columns definition for header is required in version 2"
			data := readConfig("config_test_v2_header_no_column.yml")
			config, err := ParseConfig(data)
			Expect(config).To(BeNil())
			Expect(err.Error()).To(ContainSubstring(errorMsg))
		}()
	})

	It("key value has different format", func() {
		data := readConfig("config_test_v2_key_value.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Key.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
		_, ok = config.Input.Value.(*shared.DelimitedSourceDataFormat)
		Expect(ok).To(BeTrue())
	})

	It("with meta correct", func() {
		data := readConfig("config_test_v2_with_meta.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Meta.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
	})

	It("with meta correct", func() {
		data := readConfig("config_test_v2_with_meta_value.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Meta.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
	})

	It("with header correct", func() {
		data := readConfig("config_test_v2_with_header_value.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		_, ok := config.Input.Header.(*shared.JSONSourceDataFormat)
		Expect(ok).To(BeTrue())
	})

	It("CSV with delimiter option", func() {
		data := readConfig("config_test_csv_delimiter_option.yml")
		config, err := ParseConfig(data)
		Expect(err).To(BeNil())
		v, ok := config.Input.Value.(*shared.CSVSourceDataFormat)
		Expect(ok).To(BeTrue())
		Expect(v.Delimiter).To(Equal(`\t`))
	})

	It("illegal READ_BUFFER", func() {
		data := readConfig("config_test_v2_illegal_read_buffer.yml")
		_, err := ParseConfig(data)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Equal("READ_BUFFER can't be negative"))
	})

	Describe("config file with TASK", func() {
		It("Task config", func() {
			data := readConfig("config_test_v2_task.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Task.BatchSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Task.BatchInterval).To(Equal(uint64(5)))
			Expect(config.Task.PrepareSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
			Expect(config.Task.TeardownSQL).To(Equal("UDF_OR_SQL_TO_RUN"))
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

	Describe("config file with ALERT", func() {
		It("Schedule config", func() {
			data := readConfig("config_test_v2_alert.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Alert.Command).To(Equal("/tmp/alert.sh"))
			Expect(config.Alert.Workdir).To(Equal("/home/gpadmin/"))
			Expect(config.Alert.Timeout).To(Equal("10s"))
		})
	})

	Describe("config file with partial partitions", func() {
		It("partial partitions config", func() {
			data := readConfig("config_test_v2_partitions.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())

			parts := config.Source.GetPartitions()
			results := []int{1, 2, 3, 4, 5, 7}
			for i, part := range parts {
				Expect(part).To(Equal(results[i]))
			}
		})
		It("partial partitions config with single partition", func() {
			data := readConfig("config_test_v2_partitions_single.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			parts := config.Source.GetPartitions()
			Expect(len(parts)).To(Equal(1))
			Expect(parts[0]).To(Equal(1))
		})
		It("partial partitions config with empty partition list", func() {
			data := readConfig("config_test_v2_partitions_empty_list.yml")
			_, err := ParseConfig(data)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(err, ErrPartitionRangeFormatInvalid)).To(BeTrue(), err.Error())
		})
		It("partial partitions config with invalid range format", func() {
			data := readConfig("config_test_v2_partitions_invalid_range.yml")
			_, err := ParseConfig(data)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(err, ErrPartitionRangeFormatInvalid)).To(BeTrue(), err.Error())
		})
		It("partial partitions config with invalid index", func() {
			data := readConfig("config_test_v2_partitions_invalid_index.yml")
			_, err := ParseConfig(data)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(err, ErrPartitionRangeIndexInvalid)).To(BeTrue(), err.Error())
		})
		It("partial partitions config with invalid number", func() {
			data := readConfig("config_test_v2_partitions_invalid_number.yml")
			_, err := ParseConfig(data)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(err, ErrPartitionNumberInvalid)).To(BeTrue(), err.Error())
		})
		It("partial partitions config with duplicated value", func() {
			data := readConfig("config_test_v2_partitions_duplicated.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())

			parts := config.Source.GetPartitions()
			results := []int{1, 2, 3, 4, 5, 6, 9}
			Expect(len(parts)).To(Equal(len(results)))
			for i, part := range parts {
				Expect(part).To(Equal(results[i]))
			}
		})
	})

	Describe("expression error auto save and recover", func() {
		It("auto save only", func() {
			data := readConfig("config_test_v2_with_save_failing_batch.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Commit.SaveFailingBatch).To(BeTrue())
		})
		It("auto save and recover", func() {
			data := readConfig("config_test_v2_with_save_and_recover.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			Expect(config.Commit.SaveFailingBatch).To(BeTrue())
			Expect(config.Commit.RecoverFailingBatch).To(BeTrue())
		})
		It("recover only", func() {
			data := readConfig("config_test_v2_with_recover_failing_batch.yml")
			_, err := ParseConfig(data)
			Expect(err).To(Equal(ErrRecoverNeedFailingBatch))
		})
	})
	Describe("multiple outputs test", func() {
		It("normal multiple outputs", func() {
			data := readConfig("config_test_v2_multiple_outputs.yml")
			config, err := ParseConfig(data)
			Expect(err).To(BeNil())
			outputs := config.GetGreenplumOutputs()
			Expect(len(outputs)).To(Equal(2))
		})
		It("both output and outputs are configured, should return error", func() {
			data := readConfig("config_test_v2_output_and_outputs.yml")
			_, err := ParseConfig(data)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageContains(err, errorBothOutputAndOutputs)).To(BeTrue())
		})
	})
	Describe("multiple outputs test", func() {
		It("with transformer correct", func() {
			data := readConfig("config_test_v2_with_transformer.yml")
			config, err := ParseConfig(data)
			Expect(err).NotTo(HaveOccurred())
			transformer := config.Input.Transformer
			Expect(transformer.Path).To(Equal("/home/gpadmin/myTransformer.so"))
			Expect(transformer.OnInit).To(Equal("MyInit"))
			Expect(transformer.Transform).To(Equal("MyTransformFunc"))

			expectedProperties := map[string]string{}
			expectedProperties["aaa"] = "bbb"
			expectedProperties["ccc"] = "ddd"
			Expect(transformer.Properties).To(Equal(expectedProperties))
		})
		It("with transformer default", func() {
			data := readConfig("config_test_v2_with_transformer_default.yml")
			config, err := ParseConfig(data)
			Expect(err).NotTo(HaveOccurred())
			transformer := config.Input.Transformer
			Expect(transformer.Path).To(Equal("/home/gpadmin/myTransformer.so"))
			Expect(transformer.OnInit).To(Equal(""))
			Expect(transformer.Transform).To(Equal("Transform"))
			Expect(transformer.Properties).To(BeNil())
		})
	})

	Describe("test BuildV2FromConfig", func() {
		It("test BuildV2FromConfig", func() {
			files := []string{
				"config_test_v2_with_transformer.yml",
				"config_test_v2_consistent_at_least.yml",
				"config_test_v2_key_avro.yml",
			}
			for _, file := range files {
				data := readConfig(file)
				expected, err := ParseConfigV2(data)
				Expect(err).NotTo(HaveOccurred())
				err = expected.Schedule.Validate()
				Expect(err).NotTo(HaveOccurred())

				err = expected.Alert.Validate()
				Expect(err).NotTo(HaveOccurred())

				config, err := ParseConfig(data)
				Expect(err).NotTo(HaveOccurred())
				got, err := BuildV2FromConfig(config)
				Expect(err).NotTo(HaveOccurred())

				Expect(expected).To(Equal(got))
			}
		})
	})
})
