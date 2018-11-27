package format

import (
	"bytes"
	"encoding/binary"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("avro formatter test", func() {
	Describe("avro formatter for avro file test", func() {
		It("avro formatter test", func() {
			format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
				Format: "AVRO",
			})
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("avro_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(0))
		})

		It("Test avro formatter FormatData", func() {
			key := []byte("12345")
			value := []byte("abcde")
			format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationKey,
			})

			formattedData := format.FormatData(key, value)
			Expect(len(formattedData)).To(Equal(13))
			Expect(string(formattedData[:4])).To(Equal("ORVA"))
			var length int32
			buf := bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))

			format = NewFormat(&kafkaconfig.ConfigKafkaInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationValue,
			})
			formattedData = format.FormatData(key, value)
			buf = bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})
	})
})
