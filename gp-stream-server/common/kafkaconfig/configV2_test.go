package kafkaconfig

import (
	"io/ioutil"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

func ParseConfigV2FromFile(configFile string) *ConfigV2 {
	data, err := ioutil.ReadFile(configFile)
	if err != nil {
		gplog.Fatal(errors.Errorf("Failed to read config file \"%s\": %v", configFile, err), "")
	}
	return ParseConfigV2(data)
}

var _ = Describe("config test v2", func() {
	It("value only, CSV allowed", func() {
		configFile := getConfigPath("config_test_v2_value_only.yml")
		config := ParseConfig(configFile)
		Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
	})

	It("key only, CSV allowed", func() {
		configFile := getConfigPath("config_test_v2_key_only.yml")
		config := ParseConfig(configFile)
		Expect(config.Kafka.Input.Option.Format).To(Equal("CSV"))
	})

	It("key value has CSV, CSV forbidden", func() {
		func() {
			configFile := getConfigPath("config_test_v2_key_value_both_csv.yml")
			defer testhelper.ShouldPanicWithMessage("CSV is not supported when key and value are both speicified")
			ParseConfig(configFile)
		}()
		func() {
			configFile := getConfigPath("config_test_v2_key_value_key_csv.yml")
			defer testhelper.ShouldPanicWithMessage("CSV is not supported when key and value are both speicified")
			ParseConfig(configFile)
		}()
		func() {
			configFile := getConfigPath("config_test_v2_key_value_value_csv.yml")
			defer testhelper.ShouldPanicWithMessage("CSV is not supported when key and value are both speicified")
			ParseConfig(configFile)
		}()
	})

	It("key and value are configured, both should have columns definition", func() {
		func() {
			defer testhelper.ShouldPanicWithMessage("Columns definition for key is required in version 2")
			configFile := getConfigPath("config_test_v2_key_value_key_no_column.yml")
			ParseConfig(configFile)
		}()
		func() {
			defer testhelper.ShouldPanicWithMessage("Columns definition for value is required in version 2")
			configFile := getConfigPath("config_test_v2_key_value_value_no_column.yml")
			ParseConfig(configFile)
		}()
		func() {
			defer testhelper.ShouldPanicWithMessage("Columns definition for key is required in version 2")
			configFile := getConfigPath("config_test_v2_key_value_both_no_column.yml")
			ParseConfig(configFile)
		}()
		func() {
			defer testhelper.ShouldPanicWithMessage("Columns definition for value is required in version 2")
			configFile := getConfigPath("config_test_v2_value_only_no_column.yml")
			ParseConfig(configFile)
		}()
		func() {
			defer testhelper.ShouldPanicWithMessage("Columns definition for key is required in version 2")
			configFile := getConfigPath("config_test_v2_key_only_no_column.yml")
			ParseConfig(configFile)
		}()

	})

	It("key value has different format", func() {
		configFile := getConfigPath("config_test_v2_key_value.yml")
		config := ParseConfig(configFile)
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
})
