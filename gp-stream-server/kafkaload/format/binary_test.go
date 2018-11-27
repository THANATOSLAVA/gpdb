package format

import (
	"bytes"
	"encoding/binary"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("binary formatter test", func() {
	Describe("binary formatter test", func() {
		It("binary formatter test", func() {
			format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
				Format:   "BINARY",
				Location: kafkaconfig.DataLocationValue,
			})
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("binary_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(0))
		})

		It("Test binary formatter FormatData", func() {
			key := []byte("12345")
			value := []byte("abcde")
			format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
				Format:   "BINARY",
				Location: kafkaconfig.DataLocationValue,
			})
			formattedData := format.FormatData(key, value)
			var length int32
			buf := bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})
	})
})
