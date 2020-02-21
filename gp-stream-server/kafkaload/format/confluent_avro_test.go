package format

import (
	"encoding/binary"
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

var _ = Describe("confluent avro formatter test", func() {
	Describe("confluent avro formatter test", func() {
		It("confluent avro formatter test", func() {
			option := &shared.ConfigInputOption{}
			option.Format = "AVRO"
			option.AvroOption.SchemaURL = "http://localhost:8081"
			option.Location = kafkaconfig.DataLocationKey
			format, err := NewFormat(option)
			Expect(err).To(BeNil())

			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("confluent_avro_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(1))
			Expect(formatOptions[0]).To(Equal("schema_url_0='http://localhost:8081'"))

			key := []byte("12345")
			value := []byte("abcde")
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, key, value)
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			Expect(string(formattedData[:2])).To(Equal(confluentAvroMagic))
			length := binary.LittleEndian.Uint32(formattedData[4:8])
			Expect(length).To(Equal(uint32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))
			fdata.Free()

			option.Location = kafkaconfig.DataLocationValue
			format, err = NewFormat(option)
			Expect(err).To(BeNil())
			fdata2, err := format.FormatData(fpool, key, value)
			Expect(err).To(BeNil())
			formattedData = fdata2.Bytes()
			Expect(string(formattedData[:2])).To(Equal(confluentAvroMagic))
			length = binary.LittleEndian.Uint32(formattedData[4:8])
			Expect(length).To(Equal(uint32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})
		It("confluent avro formatter test with invalid location", func() {
			option := &shared.ConfigInputOption{}
			option.Format = "AVRO"
			option.AvroOption.SchemaURL = "http://localhost:8081"
			option.Location = kafkaconfig.DataLocationKeyValue
			format, err := NewFormat(option)
			Expect(err).To(BeNil())

			key := []byte("12345")
			value := []byte("abcde")
			fpool := NewFPool()
			_, err = format.FormatData(fpool, key, value)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))
			gplog.Debug("full err msg is:\r\n %+v", err)
		})
	})
	Describe("confluent avro formatter schema url test", func() {
		var option *shared.ConfigInputOption
		var schemaURL string
		BeforeEach(func() {
			option = &shared.ConfigInputOption{}
			option.Format = "AVRO"
			schemaURL = "0102030405060708091011121314151617181920212223242526272829303132"
		})

		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = schemaURL
			format, err := NewFormat(option)
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(1))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = fmt.Sprintf("%s%s", schemaURL, schemaURL)
			format, err := NewFormat(option)
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(2))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			option.AvroOption.SchemaURL = fmt.Sprintf("%s%s%s", schemaURL, schemaURL, "010203")
			format, err := NewFormat(option)
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(3))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
			Expect(formatOptions[2]).To(Equal("schema_url_2='010203'"))
		})
	})

})
