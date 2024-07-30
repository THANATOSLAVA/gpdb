package format

import (
	"encoding/binary"
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("confluent avro formatter test", func() {
	Describe("confluent avro formatter test", func() {
		It("confluent avro formatter test", func() {
			format, err := NewFormat(&shared.AvroSourceDataFormat{
				SchemaURL:              "http://gpadmin:changeme@localhost:8081",
				BytesToBase64:          true,
				IgnoreDeserializeError: true,
				SchemaCaOnGpdb:         "/path/to/ca",
				SchemaCertOnGpdb:       "/path/to/cert",
				SchemaKeyOnGpdb:        "/path/to/key",
				SchemaMinTlsVersion:    "1.1",
			})
			Expect(err).To(BeNil())

			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("confluent_avro_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(7))
			// password 'changeme' will be shadowed as 'SHADOW_yjJmr0aAgUz2E8jDIpUX4A=='
			Expect(formatOptions[0]).To(Equal("schema_url_0='http://gpadmin:SHADOW_yjJmr0aAgUz2E8jDIpUX4A==@localhost:8081'"))
			Expect(formatOptions[1]).To(Equal("bytes_to_base64='1'"))
			Expect(formatOptions[3]).To(Equal("schema_ca_path='/path/to/ca'"))
			Expect(formatOptions[4]).To(Equal("schema_cert_path='/path/to/cert'"))
			Expect(formatOptions[5]).To(Equal("schema_key_path='/path/to/key'"))
			Expect(formatOptions[6]).To(Equal("schema_min_tls='1.1'"))

			key := []byte("12345")
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, key)
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			Expect(string(formattedData[:2])).To(Equal(confluentAvroMagic))
			length := binary.LittleEndian.Uint32(formattedData[4:8])
			Expect(length).To(Equal(uint32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))
			fdata.Free()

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

		It("confluent avro formatter shadow password test", func() {
			schemaURL := `http://localhost:8081,http://gpadmin@localhost:8081,http://gpadmin:changeme@localhost:8081`
			shadowRes, err := shadowSchemaURL(schemaURL)
			Expect(err).To(BeNil())
			Expect(shadowRes).To(Equal("http://localhost:8081,http://gpadmin@localhost:8081,http://gpadmin:SHADOW_yjJmr0aAgUz2E8jDIpUX4A==@localhost:8081"))
		})

		It("confluent avro formatter get option test", func() {
			format, err := NewFormat(&shared.AvroSourceDataFormat{
				SchemaURL: schemaURL,
			})
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(1))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			format, err := NewFormat(&shared.AvroSourceDataFormat{
				SchemaURL: fmt.Sprintf("%s%s", schemaURL, schemaURL),
			})
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(2))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
		})
		It("confluent avro formatter get option test", func() {
			format, err := NewFormat(&shared.AvroSourceDataFormat{
				SchemaURL: fmt.Sprintf("%s%s%s", schemaURL, schemaURL, "010203"),
			})
			Expect(err).To(BeNil())
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(3))
			Expect(formatOptions[0]).To(Equal(fmt.Sprintf("schema_url_0='%s'", schemaURL)))
			Expect(formatOptions[1]).To(Equal(fmt.Sprintf("schema_url_1='%s'", schemaURL)))
			Expect(formatOptions[2]).To(Equal("schema_url_2='010203'"))
		})
	})

})
