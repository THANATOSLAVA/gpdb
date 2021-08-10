package jobconfig

import (
	"path"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var _ = Describe("config test", func() {
	Context("Config error", func() {
		It("parse non exist yaml config file", func() {
			config, err := ParseConfig("non_exist")
			Expect(config).To(BeNil())
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(msgParseConfigFailToReadFile))
		})

		It("both KAFKA and FILE exist", func() {
			configFile := path.Join("testdata", "config_test_kafka_and_file.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(util.ErrMessageContains(err, ErrBothKafkaAndFileExist)).To(BeTrue())
		})

		It("Neither KAFKA nor FILE exists", func() {
			configFile := path.Join("testdata", "config_test_empty.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(util.ErrMessageContains(err, ErrKafkaAndFileNotFound)).To(BeTrue())
		})
	})
	Context("Config is correct", func() {
		It("parse correct kafka config file", func() {
			configfile := path.Join("kafkaconfig", "config", "config_test_simple_correct.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.IsKafka()).To(BeTrue())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
		})
		It("parse correct file config file", func() {
			configfile := path.Join("fileconfig", "testdata", "config_test_simple_correct.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.File).NotTo(BeNil())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
		})

		table.DescribeTable("with meta", func(config string, want error) {
			configfile := path.Join("testdata", config)
			_, err := ParseConfig(configfile)
			Expect(util.ErrMessageContains(err, want)).To(BeTrue())

		},
			table.Entry("valid ", "config_test_kafka_with_meta_correct.yml", nil),
			table.Entry("format invalid ", "config_test_kafka_with_meta_format_invalid.yml", shared.ErrFormatInMetaInvalid),
			table.Entry("column number invalid ", "config_test_kafka_with_meta_column_number_invalid.yml", shared.ErrColumnNumberInMetaInvalid),
			table.Entry("column type invalid ", "config_test_kafka_with_meta_column_type_invalid.yml", shared.ErrColumnTypeInMetaInvalid),
		)
	})
})
