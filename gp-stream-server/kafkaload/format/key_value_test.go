package format

import (
	"encoding/binary"

	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
)

var _ = Describe("key value formatter test", func() {
	It("key value formatter empty key and value option", func() {
		option := &common.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		defer testhelper.ShouldPanicWithMessage("Must specify either KeyOption or ValueOption")
		NewFormat(option)
	})

	It("key value formatter test", func() {
		option := &common.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &common.ConfigKafkaInputOption{
			Format: "JSON",
		}
		format := NewFormat(option)
		Expect(format.GetFormat()).To(Equal("CUSTOM"))
	})

	It("key value formatter get options", func() {
		option := &common.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &common.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []common.Column{
				common.Column{
					Name: "a",
					Type: "int",
				},
			},
			Location: common.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &common.ConfigKafkaInputOption{
			Format: "AVRO",
			Columns: []common.Column{
				common.Column{
					Name: "b",
					Type: "int",
				},
				common.Column{
					Name: "c",
					Type: "int",
				},
			},
			Location: common.DataLocationValue,
		}
		option.KeyValueOption.ValueOption.AvroOption.SchemaURL = "http://localhost:8081"
		format := NewFormat(option)
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(3))
		Expect(options[0]).To(Equal("key_columns='1'"))
		Expect(options[1]).To(Equal("value_columns='2'"))
		Expect(options[2]).To(Equal("value_schema_url_0='http://localhost:8081'"))
	})

	It("key value formatter FormatData", func() {
		option := &common.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &common.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []common.Column{
				common.Column{
					Name: "c1",
					Type: "json",
				},
			},
			Location: common.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &common.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []common.Column{
				common.Column{
					Name: "c2",
					Type: "json",
				},
			},
			Location: common.DataLocationValue,
		}
		format := NewFormat(option)

		key := `{"key":1}`
		value := `{"value":2}`
		data := format.FormatData([]byte(key), []byte(value))

		offset := 0
		magic := string(data[offset : offset+4])
		Expect(magic).To(Equal("VKFK"))

		offset += 4
		length := binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength := uint32(len(key)+len(value)+8*2) | FlagHasKeyValue
		Expect(length).To(Equal(expectLength))

		offset += 4
		magic = string(data[offset : offset+4])
		Expect(magic).To(Equal("NOSJ"))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(key))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str := string(data[offset : offset+int(length)])
		Expect(str).To(Equal(key))

		offset += int(length)
		magic = string(data[offset : offset+4])
		Expect(magic).To(Equal("NOSJ"))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(value))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str = string(data[offset : offset+int(length)])
		Expect(str).To(Equal(value))
	})
})
