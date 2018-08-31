package format

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = PDescribe("default formatter test", func() {

	Describe("formatter is default", func() {
		var format Format
		BeforeEach(func() {
			option := &common.FormatOption{}
			option.Format = "DEFAULT"
			format = NewFormat(option)
		})

		It("default formatter get format test", func() {
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
		})

		It("Test default formatter FormatData", func() {
			data := []byte("12345 xxx")
			formattedData := format.FormatData(nil, data)
			Expect(string(formattedData[0:])).To(Equal("12345 xxx"))
		})
	})

	Describe("formatter is text", func() {
		var format Format
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			option := &common.FormatOption{}
			option.Format = "TEXT"
			format = NewFormat(option)
		})

		It("default formatter get format test", func() {
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
		})

		It("Test default formatter FormatData", func() {
			data := []byte("12345 xxx")
			formattedData := format.FormatData(nil, data)
			Expect(string(formattedData[0:])).To(Equal("12345 xxx"))
		})
	})

})
