package format

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format := NewFormat(&common.ConfigKafkaInputOption{
			Format: "CSV",
		})
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(0))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		value := []byte("12345")

		format := NewFormat(&common.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: common.DataLocationKey,
		})
		formattedData := format.FormatData(key, value)
		Expect(string(formattedData[0:])).To(Equal("abcde\n"))

		format = NewFormat(&common.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: common.DataLocationValue,
		})
		formattedData = format.FormatData(key, value)
		Expect(string(formattedData[0:])).To(Equal("12345\n"))
	})

})
