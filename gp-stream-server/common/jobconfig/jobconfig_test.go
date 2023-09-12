package jobconfig

import (
	"errors"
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
			Expect(util.ErrMessageContains(err, ErrTooManySources)).To(BeTrue())
		})

		It("both RABBITMQ and FILE exist", func() {
			configFile := path.Join("testdata", "config_test_rabbitmq_and_file.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(util.ErrMessageContains(err, ErrTooManySources)).To(BeTrue())
		})

		It("Neither KAFKA nor FILE exists", func() {
			configFile := path.Join("testdata", "config_test_empty.yml")
			config, err := ParseConfig(configFile)
			Expect(config).To(BeNil())
			Expect(util.ErrMessageContains(err, ErrNoSourcesFound)).To(BeTrue())
		})
	})
	Context("Config is correct", func() {
		It("parse correct kafka config file", func() {
			configfile := path.Join("kafkaconfig", "config", "config_test_simple_correct.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.IsForeignSourceKafka()).To(BeTrue())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
			dbConf := config.GetGreenplumConnection()
			Expect(err).To(BeNil())
			Expect(dbConf).NotTo(BeNil())
			Expect(shared.IsPasswordShadowed(dbConf.Password)).To(BeFalse())
		})
		It("parse correct kafka config file with shadowed password", func() {
			configfile := path.Join("kafkaconfig", "config", "config_test_simple_correct_with_shadowed_password.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.IsForeignSourceKafka()).To(BeTrue())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
			dbConf := config.GetGreenplumConnection()
			Expect(err).To(BeNil())
			Expect(dbConf).NotTo(BeNil())
			Expect(shared.IsPasswordShadowed(dbConf.Password)).To(BeTrue())
			Expect(shared.GetPassword(dbConf.Password)).To(ContainSubstring("KPXWD6U7VHWGCR7CJF3UZMM3PE"))
		})
		It("parse correct file config file", func() {
			configfile := path.Join("fileconfig", "testdata", "config_test_simple_correct.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.ForeignSourceFile).NotTo(BeNil())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
			dbConf := config.GetGreenplumConnection()
			Expect(err).To(BeNil())
			Expect(dbConf).NotTo(BeNil())
		})
		It("parse correct rabbitmq config file", func() {
			configfile := path.Join("rabbitmqconfig", "config", "config_test_simple_correct.yml")
			config, err := ParseConfig(configfile)
			Expect(err).To(BeNil())
			Expect(config.ForeignSourceRabbitMQ).NotTo(BeNil())
			container, err := config.GetContainer()
			Expect(container).NotTo(BeNil())
			Expect(err).To(BeNil())
			err = config.Validate()
			Expect(err).To(BeNil())
			dbConf := config.GetGreenplumConnection()
			Expect(err).To(BeNil())
			Expect(dbConf).NotTo(BeNil())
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
	Context("config detector validate", func() {
		It("no error", func() {
			detector := ConfigDetectorForV1AndV2{}
			detector.Kafka = &struct{}{}
			err := detector.validate()
			Expect(err).To(BeNil())

			detector = ConfigDetectorForV1AndV2{}
			detector.File = &struct{}{}
			err = detector.validate()
			Expect(err).To(BeNil())

			detector = ConfigDetectorForV1AndV2{}
			detector.RabbitMQ = &struct{}{}
			err = detector.validate()
			Expect(err).To(BeNil())
		})

		It("no sources found error", func() {
			detector := ConfigDetectorForV1AndV2{}
			err := detector.validate()
			Expect(errors.Is(err, ErrNoSourcesFound)).To(BeTrue())
		})

		It("too many sources error", func() {
			detector := ConfigDetectorForV1AndV2{}
			detector.Kafka = &struct{}{}
			detector.File = &struct{}{}
			err := detector.validate()
			Expect(errors.Is(err, ErrTooManySources)).To(BeTrue())

			detector.Kafka = &struct{}{}
			detector.RabbitMQ = &struct{}{}
			err = detector.validate()
			Expect(errors.Is(err, ErrTooManySources)).To(BeTrue())

			detector.File = &struct{}{}
			detector.RabbitMQ = &struct{}{}
			err = detector.validate()
			Expect(errors.Is(err, ErrTooManySources)).To(BeTrue())
		})
	})
})
