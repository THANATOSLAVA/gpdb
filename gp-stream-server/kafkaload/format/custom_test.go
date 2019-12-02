package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("custom formatter test", func() {

	Describe("formatter is custom", func() {
		It("custom formatter get format test", func() {
			key := []byte("key")
			value := []byte("value")

			option := &shared.ConfigInputOption{}
			option.Format = "CUSTOM"
			option.CustomOption.Name = "test"
			option.CustomOption.ParamStr = "a='1'"
			option.Location = kafkaconfig.DataLocationKey
			format, err := NewFormat(option)
			Expect(err).To(BeNil())

			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("test"))
			Expect(format.GetFormatOption()[0]).To(Equal("a='1'"))
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, key, value)
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			Expect(formattedData).To(Equal(key))

			option.Location = kafkaconfig.DataLocationValue
			format, err = NewFormat(option)
			Expect(err).To(BeNil())
			fdata2, err := format.FormatData(fpool, key, value)
			Expect(err).To(BeNil())
			formattedData = fdata2.Bytes()
			Expect(formattedData).To(Equal(value))
			fdata2.Free()
			fdata.Free()
		})
	})
})
