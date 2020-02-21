package format

import (
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

var _ = Describe("key value formatter test", func() {
	It("key value formatter empty key and value option", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "KEYVALUE"
		_, err := NewFormat(option)
		Expect(err.Error()).Should(Equal(ErrInvalidKeyValueFmt.Error()))

	})

	It("key value formatter test", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &shared.ConfigInputOption{
			Format: "JSON",
		}
		format, err := NewFormat(option)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(ErrInvalidKeyValueFmt.Error()))
	})

	It("key value formatter get options", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &shared.ConfigInputOption{
			Format: "JSON",
			Columns: []shared.Column{
				shared.Column{
					Name: "a",
					Type: "int",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &shared.ConfigInputOption{
			Format: "AVRO",
			Columns: []shared.Column{
				shared.Column{
					Name: "b",
					Type: "int",
				},
				shared.Column{
					Name: "c",
					Type: "int",
				},
			},
			Location: kafkaconfig.DataLocationValue,
		}
		option.KeyValueOption.ValueOption.AvroOption.SchemaURL = "http://localhost:8081"
		format, err := NewFormat(option)
		Expect(err).To(BeNil())
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(3))
		Expect(options[0]).To(Equal("key_columns='1'"))
		Expect(options[1]).To(Equal("value_columns='2'"))
		Expect(options[2]).To(Equal("value_schema_url_0='http://localhost:8081'"))
	})

	It("key value formatter FormatData", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &shared.ConfigInputOption{
			Format: "JSON",
			Columns: []shared.Column{
				shared.Column{
					Name: "c1",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &shared.ConfigInputOption{
			Format: "JSON",
			Columns: []shared.Column{
				shared.Column{
					Name: "c2",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationValue,
		}
		format, err := NewFormat(option)
		Expect(err).To(BeNil())

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value)
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		offset := 0
		magic := string(data[offset : offset+2])
		Expect(magic).To(Equal(keyValueMagic))

		offset += 2
		flag := binary.LittleEndian.Uint16(data[offset : offset+2])
		expectFlag := uint16(flagHasKey | flagHasValue)
		Expect(flag).To(Equal(expectFlag))

		offset += 2
		length := binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength := uint32(len(key) + len(value) + 8*2)
		Expect(length).To(Equal(expectLength))

		offset += 4
		magic = string(data[offset : offset+2])
		Expect(magic).To(Equal(jsonMagic))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(key))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str := (data[offset : offset+int(length)])
		Expect(str).To(Equal(key))

		offset += int(length)
		magic = string(data[offset : offset+2])
		Expect(magic).To(Equal(jsonMagic))

		offset += 4
		length = binary.LittleEndian.Uint32(data[offset : offset+4])
		expectLength = uint32(len(value))
		Expect(length).To(Equal(expectLength))

		offset += 4
		str = (data[offset : offset+int(length)])
		Expect(str).To(Equal(value))
	})

	It("key value formatter FormatData with invalid location", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "KEYVALUE"
		option.KeyValueOption.KeyOption = &shared.ConfigInputOption{
			Format: "JSON",
			Columns: []shared.Column{
				shared.Column{
					Name: "c1",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationKey,
		}
		option.KeyValueOption.ValueOption = &shared.ConfigInputOption{
			Format: "JSON",
			Columns: []shared.Column{
				shared.Column{
					Name: "c2",
					Type: "json",
				},
			},
			Location: kafkaconfig.DataLocationValue,
		}

		option.KeyValueOption.KeyOption.Location = kafkaconfig.DataLocationKeyValue
		format, err := NewFormat(option)
		Expect(err).To(BeNil())

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)

		fpool := NewFPool()
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))

		option.KeyValueOption.KeyOption.Location = kafkaconfig.DataLocationKey
		option.KeyValueOption.ValueOption.Location = kafkaconfig.DataLocationKeyValue

		format, err = NewFormat(option)
		Expect(err).To(BeNil())
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))

	})
})
