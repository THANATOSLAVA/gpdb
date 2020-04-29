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
			fdata, err := format.FormatData(fpool, key)
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			Expect(formattedData).To(Equal(key))

			fdata.Free()
		})
	})
})
