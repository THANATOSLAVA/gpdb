package format

import (
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("key value formatter test", func() {
	It("key value formatter empty key or value option", func() {
		format, err := NewMultiFormatContainer(nil, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(ErrInvalidKeyValueFmt.Error()))

		source := &shared.JSONFormat{}
		format, err = NewMultiFormatContainer(source, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(ErrInvalidKeyValueFmt.Error()))

		format, err = NewMultiFormatContainer(nil, source)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(ErrInvalidKeyValueFmt.Error()))
	})

	It("key value formatter get options", func() {
		key := &shared.JSONFormat{
			Column: shared.Column{
				Name: "a",
				Type: "int",
			},
		}
		value := &shared.AvroFormat{
			SourceColumnName: "b",
			SchemaURL:        "http://localhost:8081",
		}
		format, err := NewMultiFormatContainer(key, value)
		Expect(err).To(BeNil())
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(3))
		Expect(options[0]).To(Equal("key_columns='1'"))
		Expect(options[1]).To(Equal("value_columns='1'"))
		Expect(options[2]).To(Equal("value_schema_url_0='http://localhost:8081'"))
	})

	It("key value formatter FormatData", func() {
		keySource := &shared.JSONFormat{
			Column: shared.Column{
				Name: "c1",
				Type: "json",
			},
		}
		valueSource := &shared.JSONFormat{
			Column: shared.Column{
				Name: "c2",
				Type: "json",
			},
		}
		format, err := NewMultiFormatContainer(keySource, valueSource)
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
})
