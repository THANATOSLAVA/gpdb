package format

import (
	"bytes"
	"encoding/binary"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("json formatter test", func() {
	It("json formatter get format test", func() {
		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
		})
		Expect(format.GetFormat()).To(Equal("CUSTOM"))
		Expect(format.GetFormatFunction()).To(Equal("json_in"))
		Expect(len(format.GetFormatOption())).To(Equal(0))
	})

	It("Test json formatter FormatData", func() {
		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "JSON",
			Location: kafkaconfig.DataLocationKey,
		})

		key := []byte("12345")
		value := []byte("abcde")
		formattedData := format.FormatData(key, value)
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:4])).To(Equal("NOSJ"))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))

		format = NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "JSON",
			Location: kafkaconfig.DataLocationValue,
		})
		formattedData = format.FormatData(key, value)
		buf = bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("abcde"))
	})

})
