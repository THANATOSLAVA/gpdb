package format

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = PDescribe("default formatter test", func() {

	Describe("formatter is default", func() {
		var format Format
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			cfg := &Config{}
			cfg.Kafka.Input.Format = "DEFAULT"
			format = NewFormat(cfg)
		})

		It("default formatter get format test", func() {
			Expect(format.GetFormatter()).To(Equal("CUSTOM"))
		})

		It("default formatter get option test", func() {
			Expect(format.GetOption()).To(Equal("formatter='DEFAULT'"))
		})

		It("Test default formatter FormatData", func() {
			data := []byte("12345 xxx")
			formattedData := format.FormatData(data)
			Expect(string(formattedData[0:])).To(Equal("12345 xxx"))
		})
	})

	Describe("formatter is text", func() {
		var format Format
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			cfg := &Config{}
			cfg.Kafka.Input.Format = "TEXT"
			format = NewFormat(cfg)
		})

		It("default formatter get format test", func() {
			Expect(format.GetFormatter()).To(Equal("CUSTOM"))
		})

		It("default formatter get option test", func() {
			Expect(format.GetOption()).To(Equal("formatter='TEXT'"))
		})

		It("Test default formatter FormatData", func() {
			data := []byte("12345 xxx")
			formattedData := format.FormatData(data)
			Expect(string(formattedData[0:])).To(Equal("12345 xxx"))
		})
	})

})
