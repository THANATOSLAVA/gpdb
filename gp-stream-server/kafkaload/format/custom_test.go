package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("custom formatter test", func() {

	Describe("formatter is custom", func() {
		It("custom formatter get format test", func() {
			key := []byte("key")
			value := []byte("value")

			option := &kafkaconfig.ConfigKafkaInputOption{}
			option.Format = "CUSTOM"
			option.CustomOption.Name = "test"
			option.CustomOption.ParamStr = "a='1'"
			option.Location = kafkaconfig.DataLocationKey
			format := NewFormat(option)

			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("test"))
			Expect(format.GetFormatOption()[0]).To(Equal("a='1'"))
			Expect(format.FormatData(key, value)).To(Equal(key))
			option.Location = kafkaconfig.DataLocationValue
			format = NewFormat(option)
			Expect(format.FormatData(key, value)).To(Equal(value))
		})
	})
})
