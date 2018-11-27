package format

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format: "CSV",
		})
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(0))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		value := []byte("12345")

		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKey,
		})
		formattedData := format.FormatData(key, value)
		Expect(string(formattedData[0:])).To(Equal("abcde\n"))

		format = NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationValue,
		})
		formattedData = format.FormatData(key, value)
		Expect(string(formattedData[0:])).To(Equal("12345\n"))
	})

})
