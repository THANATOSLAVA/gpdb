package format

import (
	"bytes"
	"encoding/binary"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("delimited formatter test", func() {
	It("delimited formatter get format test", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "DELIMITED"
		option.DelimitedOption.Delimiter = "abc"
		format := NewFormat(option)

		Expect(format.GetFormat()).To(Equal("CUSTOM"))
		Expect(format.GetFormatFunction()).To(Equal("delimited_in"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(1))
		Expect(options[0]).To(Equal("delimiter='abc'"))
	})

	It("Test delimited formatter FormatData", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "DELIMITED"
		option.DelimitedOption.Delimiter = "abc"

		key := []byte("12345")
		value := []byte("abcde")

		option.Location = kafkaconfig.DataLocationKey
		format := NewFormat(option)
		formattedData := format.FormatData(key, value)
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:4])).To(Equal("ILED"))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))

		option.Location = kafkaconfig.DataLocationValue
		format = NewFormat(option)
		formattedData = format.FormatData(key, value)
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:4])).To(Equal("ILED"))
		buf = bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("abcde"))
	})

})
