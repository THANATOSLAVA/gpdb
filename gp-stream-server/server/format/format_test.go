package format

import (
	"bytes"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

type unknownFormat struct{}

// GetColumns returns Columns list
func (uf *unknownFormat) GetColumns() []shared.Column {
	return nil
}

var _ = Describe("format test", func() {
	It("unsupported format", func() {
		_, err := NewFormat(&unknownFormat{})
		Expect(err.Error()).Should(Equal("unknown formatter type"))
	})
	It("GetFormatOptions csv test", func() {
		source := &shared.CSVSourceDataFormat{}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())
		options := GetFormatOptions(format)
		Expect(options).To(Equal(""))
	})

	It("GetFormatOptions delimited test", func() {
		source := &shared.DelimitedSourceDataFormat{
			Delimiter: "||",
			Quote:     "|",
			Escape:    ";",
			EolPrefix: "$$&&**",
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='delimited_in', delimiter='||',eol_prefix='$$&&**',escape=E'\\x3b',quote=E'\\x7c'"))
	})

	It("GetFormatOptions json test", func() {
		source := &shared.JSONSourceDataFormat{}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='json_in'"))
	})

	It("GetFormatOptions avro test", func() {
		source := &shared.AvroSourceDataFormat{}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='avro_in'"))
	})

	It("GetFormatOptions avro test", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaURL: "http://gpadmin:changeme@localhost:8081",
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='confluent_avro_in', schema_url_0='http://gpadmin:changeme@localhost:8081'"))
	})

	It("SchemaURL with ShadowPasswd is false", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaURL:    "http://gpadmin:changeme@localhost:8081",
			ShadowPasswd: false,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(
			Equal("formatter='confluent_avro_in', schema_url_0='http://gpadmin:changeme@localhost:8081'"))
	})

	It("SchemaURL with ShadowPasswd is true", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaURL:    "http://gpadmin:changeme@localhost:8081",
			ShadowPasswd: true,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		// password 'changeme' will be shadowed as 'SHADOW_yjJmr0aAgUz2E8jDIpUX4A=='
		Expect(options).To(
			Equal("formatter='confluent_avro_in', schema_url_0='http://gpadmin:SHADOW_yjJmr0aAgUz2E8jDIpUX4A==@localhost:8081',shadow_passwd='1'"))
	})

	It("BytesToBase64 set with SchemaURL", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaURL:     "http://gpadmin:changeme@localhost:8081",
			BytesToBase64: true,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(
			Equal("formatter='confluent_avro_in', schema_url_0='http://gpadmin:changeme@localhost:8081',bytes_to_base64='1'"))
	})

	It("BytesToBase64 set without SchemaURL", func() {
		source := &shared.AvroSourceDataFormat{
			BytesToBase64: true,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='avro_in', bytes_to_base64='1'"))
	})

	It("BytesToBase64 SchemaURL both are not set", func() {
		source := &shared.AvroSourceDataFormat{}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='avro_in'"))
	})

	It("SchemaPathOnGpdb set", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaPathOnGpdb: `/path/to/json`,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='avro_in', schema_json_path='/path/to/json'"))
	})

	It("SchemaPathOnGpdb and BytesToBase64 both set", func() {
		source := &shared.AvroSourceDataFormat{
			SchemaPathOnGpdb: `/path/to/json`,
			BytesToBase64:    true,
		}
		format, err := NewSingleFormatContainer(source, kafkaconfig.DataLocationValue)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal("formatter='avro_in', bytes_to_base64='1',schema_json_path='/path/to/json'"))
	})
})

var magic = "mymagic"

// var typ = "josn"
// var key = bytes.Repeat([]byte("always by kind"), 100)
var magicBytes = []byte(magic)

var value = bytes.Repeat([]byte("keep it simple"), 1000)
var fpool0, fpool1, fpool = NewFPool(), NewFPool(), NewFPool() //nolint

// origin function
// func BenchmarkOriginFormatData(t *testing.B) {
// 	for i := 0; i < t.N; i++ {
// 		originFormatData(magic, kafkaconfig.DataLocationValue, typ, key, value)
// 	}
// }

//// using copy
//func BenchmarkBaseFormatDataWithPoolUsingCopy(t *testing.B) {
//	for i := 0; i < t.N; i++ {
//		formatDataWithPoolUsingCopy(fpool0, magic, typ, value)
//	}
//}
//
//// new approch with pool
//func BenchmarkFormatDataWithPool(t *testing.B) {
//	for i := 0; i < t.N; i++ {
//		v, _ := formatDataWithPoolBinaryWrite(fpool1, typ, value, magicBytes)
//		v.Bytes()
//		v.Free()
//	}
//}

// new approch witt pool and without binary write
func BenchmarkFormatDataWithPoolWithoutBinaryWrite(t *testing.B) {
	for i := 0; i < t.N; i++ {
		v, _ := formatData(fpool, value, magicBytes)
		v.Bytes()
		v.Free()
	}
}

//var csv = &CSVAndTextFormat{
//	location: kafkaconfig.DataLocationValue,
//}
//
//func BenchmarkCSVOriginFormatData(t *testing.B) {
//	for i := 0; i < t.N; i++ {
//		csv.originFormatData(key, value)
//	}
//}
//
//func BenchmarkCSVFormatData(t *testing.B) {
//	for i := 0; i < t.N; i++ {
//		v, _ := csv.FormatData(fpool1, key, value)
//		v.Bytes()
//		if i%5 == 0 {
//			v.Free()
//		}
//	}
//}
