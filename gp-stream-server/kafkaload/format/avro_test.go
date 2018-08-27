package format

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("avro formatter test", func() {

	Describe("avro formatter for avro file test", func() {
		var format Format
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			cfg := &Config{}
			cfg.Kafka.Input.Format = "AVRO"
			format = NewFormat(cfg)
		})

		It("avro formatter get format test", func() {
			Expect(format.GetFormatter()).To(Equal("CUSTOM"))
		})

		It("avro formatter get option test", func() {
			Expect(format.GetOption()).To(Equal("formatter='avro_in'"))
		})

		It("Test avro formatter FormatData", func() {
			data := []byte("12345")
			formattedData := format.FormatData(data)
			Expect(len(formattedData)).To(Equal(13))
			Expect(string(formattedData[:4])).To(Equal("ORVA"))
			var length int32
			buf := bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))
		})
	})

	Describe("avro formatter with schema url test", func() {
		var format Format
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			cfg := &Config{}
			cfg.Kafka.Input.Format = "AVRO"
			cfg.Kafka.Input.AvroOption.SchemaURL = "http://localhost:8081"
			format = NewFormat(cfg)
		})

		It("avro formatter get format test", func() {
			Expect(format.GetFormatter()).To(Equal("CUSTOM"))
		})

		It("avro formatter get option test", func() {
			Expect(format.GetOption()).To(Equal("formatter='confluent_avro_in',schema_url_0='http://localhost:8081'"))
		})
	})
	Describe("avro formatter schema url test", func() {
		var cfg *Config
		var format Format
		var schemaURL string
		BeforeEach(func() {
			gplog.InitializeLogging("gpkafkaload", "")
			cfg = &Config{}
			cfg.Kafka.Input.Format = "AVRO"
			schemaURL = "0102030405060708091011121314151617181920212223242526272829303132"
		})

		It("avro formatter get option test", func() {
			cfg.Kafka.Input.AvroOption.SchemaURL = schemaURL
			format = NewFormat(cfg)
			Expect(format.GetOption()).To(Equal(fmt.Sprintf("formatter='confluent_avro_in',schema_url_0='%s'", schemaURL)))
		})
		It("avro formatter get option test", func() {
			cfg.Kafka.Input.AvroOption.SchemaURL = fmt.Sprintf("%s%s", schemaURL, schemaURL)
			format = NewFormat(cfg)
			Expect(format.GetOption()).To(Equal(fmt.Sprintf("formatter='confluent_avro_in',schema_url_0='%s',schema_url_1='%s'", schemaURL, schemaURL)))
		})
		It("avro formatter get option test", func() {
			cfg.Kafka.Input.AvroOption.SchemaURL = fmt.Sprintf("%s%s%s", schemaURL, schemaURL, "010203")
			format = NewFormat(cfg)
			Expect(format.GetOption()).To(Equal(fmt.Sprintf("formatter='confluent_avro_in',schema_url_0='%s',schema_url_1='%s',schema_url_2='%s'", schemaURL, schemaURL, "010203")))
		})
	})

})
