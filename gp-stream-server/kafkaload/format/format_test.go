package format

import (
	"bytes"
	"testing"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("format test", func() {
	It("unsupported format", func() {
		_, err := NewFormat(&shared.ConfigInputOption{
			Format: "aaa",
		})
		Expect(err.Error()).Should(Equal("aaa formatter is not supported!"))
	})
	It("GetFormatOption csv test", func() {
		option := shared.ConfigInputOption{
			Format: "CSV",
		}
		format, err := NewFormat(&option)
		Expect(err).To(BeNil())
		options := GetFormatOption(format)
		Expect(options).To(Equal(""))
	})

	It("GetFormatOption delimited test", func() {
		option := shared.ConfigInputOption{
			Format: "DELIMITED",
		}
		option.DelimitedOption.Delimiter = "|"
		format, err := NewFormat(&option)
		Expect(err).To(BeNil())
		options := GetFormatOption(format)
		Expect(options).To(Equal("formatter='delimited_in', delimiter='|'"))
	})

	It("GetFormatOption json test", func() {
		option := shared.ConfigInputOption{
			Format: "JSON",
		}
		format, err := NewFormat(&option)
		Expect(err).To(BeNil())
		options := GetFormatOption(format)
		Expect(options).To(Equal("formatter='json_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := shared.ConfigInputOption{
			Format: "AVRO",
		}
		format, err := NewFormat(&option)
		Expect(err).To(BeNil())
		options := GetFormatOption(format)
		Expect(options).To(Equal("formatter='avro_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := shared.ConfigInputOption{
			Format: "AVRO",
		}
		option.AvroOption.SchemaURL = "http://localhost:8081"
		format, err := NewFormat(&option)
		Expect(err).To(BeNil())
		options := GetFormatOption(format)
		Expect(options).To(Equal("formatter='confluent_avro_in', schema_url_0='http://localhost:8081'"))
	})
})

var magic, typ = "mymagic", "josn"
var magicBytes = []byte(magic)
var key = bytes.Repeat([]byte("always by kind"), 100)
var value = bytes.Repeat([]byte("keep it simple"), 1000)
var fpool0, fpool1, fpool = NewFPool(), NewFPool(), NewFPool() //nolint

// origin function
func BenchmarkOriginFormatData(t *testing.B) {
	for i := 0; i < t.N; i++ {
		originFormatData(magic, kafkaconfig.DataLocationValue, typ, key, value)
	}
}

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
