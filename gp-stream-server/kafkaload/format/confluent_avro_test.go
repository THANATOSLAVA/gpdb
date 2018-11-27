package format

import (
	"encoding/binary"
	"fmt"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

var _ = Describe("confluent avro formatter test", func() {
	Describe("confluent avro formatter test", func() {
		It("confluent avro formatter test", func() {
			option := &kafkaconfig.ConfigKafkaInputOption{}
			option.Format = "AVRO"
			option.AvroOption.SchemaURL = "http://localhost:8081"
			option.Location = kafkaconfig.DataLocationKey
			format := NewFormat(option)

			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("confluent_avro_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(1))
			Expect(formatOptions[0]).To(Equal("schema_url_0='http://localhost:8081'"))

			key := []byte("12345")
			value := []byte("abcde")
			formattedData := format.FormatData(key, value)
			Expect(string(formattedData[:4])).To(Equal("RSVA"))
			length := binary.LittleEndian.Uint32(formattedData[4:8])
			Expect(length).To(Equal(uint32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))

			option.Location = kafkaconfig.DataLocationValue
			format = NewFormat(option)
			formattedData = format.FormatData(key, value)
			Expect(string(formattedData[:4])).To(Equal("RSVA"))
			length = binary.LittleEndian.Uint32(formattedData[4:8])
			Expect(length).To(Equal(uint32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})
	})
	Describe("confluent avro formatter schema url test", func() {
		var option *kafkaconfig.ConfigKafkaInputOption
		var format Format
		var schemaURL string
		BeforeEach(func() {
			option = &kafkaconfig.ConfigKafkaInputOption{}
			option.Format = "AVRO"
			schemaURL = "0102030405060708091011121314151617181920212223242526272829303132"
		})

		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = schemaURL
			format = NewFormat(option)
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(1))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = fmt.Sprintf("%s%s", schemaURL, schemaURL)
			format = NewFormat(option)
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(2))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = fmt.Sprintf("%s%s%s", schemaURL, schemaURL, "010203")
			format = NewFormat(option)
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(3))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
			Expect(formatOptions[2]).To(Equal("schema_url_2='010203'"))
		})
	})

})
