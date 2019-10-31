package format

import (
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"
	"github.com/pivotal/gp-stream-server/utils/util"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

var _ = Describe("key value formatter test", func() {
	// FIXME(fix this case when removing panic in format)
	PIt("key value formatter empty key and value option", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		defer testhelper.ShouldPanicWithMessage("Must specify either KeyOption or ValueOption")
		NewFormat(option)
	})

	// FIXME(fix this case when removing panic in format)
	PIt("key value formatter test", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
		}
		format := NewFormat(option)
		Expect(format.GetFormat()).To(Equal("CUSTOM"))
	})

	It("key value formatter get options", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "a",
					Type: "int",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "AVRO",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "b",
					Type: "int",
				},
				kafkaconfig.Column{
					Name: "c",
					Type: "int",
				},
			},
			Location: kafkaconfig.DataLocationValue,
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
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "c1",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "c2",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationValue,
		}
		format := NewFormat(option)

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value)
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		offset := 0
		magic := string(data[offset : offset+4])
		Expect(magic).To(Equal("VKFK"))

		offset += 4
		length := binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength := uint32(len(key)+len(value)+8*2) | flagHasKeyValue
		Expect(length).To(Equal(expectLength))

		offset += 4
		magic = string(data[offset : offset+4])
		Expect(magic).To(Equal("NOSJ"))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(key))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str := (data[offset : offset+int(length)])
		Expect(str).To(Equal(key))

		offset += int(length)
		magic = string(data[offset : offset+4])
		Expect(magic).To(Equal("NOSJ"))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(value))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str = (data[offset : offset+int(length)])
		Expect(str).To(Equal(value))
	})

	// FIXME(fix this case when removing the panic in format)
	PIt("key value formatter FormatData with invalid location", func() {
		option := &kafkaconfig.ConfigKafkaInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "c1",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
			Columns: []kafkaconfig.Column{
				kafkaconfig.Column{
					Name: "c2",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationValue,
		}

		option.KeyValueOption.KeyOption.Location = kafkaconfig.DataLocationKeyValue
		format := NewFormat(option)

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)

		fpool := NewFPool()
		_, err := format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))

		option.KeyValueOption.KeyOption.Location = kafkaconfig.DataLocationKey
		option.KeyValueOption.ValueOption.Location = kafkaconfig.DataLocationKeyValue

		format = NewFormat(option)
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))

	})
})
