package format

import (
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("key value formatter test", func() {
	It("key value formatter empty key or value option", func() {
		source := &shared.JSONSourceDataFormat{}
		format, err := NewMultiFormatContainer(nil, nil, nil, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(errInvalidKeyValueFmt.Error()))

		format, err = NewMultiFormatContainer(nil, nil, source, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(errInvalidKeyValueFmt.Error()))

		format, err = NewMultiFormatContainer(source, nil, nil, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(errInvalidKeyValueFmt.Error()))

		format, err = NewMultiFormatContainer(nil, source, nil, nil)
		Expect(format).To(BeNil())
		Expect(err.Error()).Should(Equal(errInvalidKeyValueFmt.Error()))
	})

	It("key value meta formatter get options", func() {
		key, err := shared.NewJSONSourceDataFormat("a", "json", false, "")
		Expect(err).To(BeNil())
		value, err := shared.NewAvroSourceDataFormat(
			&shared.AvroSourceDataFormatOpts{
				SourceColumnName:       "b",
				SchemaURL:              "http://gpadmin:changeme@localhost:8081",
				IgnoreDeserializeError: true})
		Expect(err).To(BeNil())
		meta, err := shared.NewJSONSourceDataFormat("m", "json", false, "")
		Expect(err).To(BeNil())
		format, err := NewMultiFormatContainer(key, value, meta, nil)
		Expect(err).To(BeNil())
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(5))
		Expect(options[0]).To(Equal("key_columns='1'"))
		Expect(options[1]).To(Equal("value_columns='1'"))
		// password 'changeme' will be shadowed as 'SHADOW_yjJmr0aAgUz2E8jDIpUX4A=='
		Expect(options[2]).To(Equal("value_schema_url_0='http://gpadmin:SHADOW_yjJmr0aAgUz2E8jDIpUX4A==@localhost:8081'"))
		Expect(options[3]).To(Equal("value_ignore_deserialize_error='1'"))
		Expect(options[4]).To(Equal("meta_columns='1'"))

	})

	It("key value formatter FormatData", func() {
		keySource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c1",
				Type: "json",
			},
		}
		valueSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c2",
				Type: "json",
			},
		}
		format, err := NewMultiFormatContainer(keySource, valueSource, nil, nil)
		Expect(err).To(BeNil())

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)
		keyChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  key,
		}
		valueChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  value,
		}

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value, nil, nil, "")
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		expectFlag := uint16(flagHasKey | flagHasValue)
		expectLength := uint32(len(key) + len(value) + 8*2)

		checkMultiFormat(data, expectFlag, expectLength)

		offset := 8
		keyChecker.check(data[offset:])
		offset += 8 + len(key)
		valueChecker.check(data[offset:])
	})

	It("value meta formatter FormatData", func() {
		metaSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c1",
				Type: "json",
			},
		}
		valueSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c2",
				Type: "json",
			},
		}
		format, err := NewMultiFormatContainer(nil, valueSource, metaSource, nil)
		Expect(err).To(BeNil())

		meta := []byte(`{"meta":1}`)
		value := []byte(`{"value":2}`)
		metaChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  meta,
		}
		valueChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  value,
		}

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, nil, value, meta, nil, "")
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		expectFlag := uint16(flagHasMeta | flagHasValue)
		expectLength := uint32(len(meta) + len(value) + 8*2)

		checkMultiFormat(data, expectFlag, expectLength)

		offset := 8
		valueChecker.check(data[offset:])
		offset += 8 + len(value)
		metaChecker.check(data[offset:])
	})

	It("key value meta formatter FormatData", func() {
		keySource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c1",
				Type: "json",
			},
		}
		valueSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c2",
				Type: "json",
			},
		}
		metaSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c3",
				Type: "json",
			},
		}
		format, err := NewMultiFormatContainer(keySource, valueSource, metaSource, nil)
		Expect(err).To(BeNil())

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)
		meta := []byte(`{"meta":3}`)

		keyChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  key,
		}
		valueChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  value,
		}
		metaChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  meta,
		}

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value, meta, nil, "")
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		expectFlag := uint16(flagHasKey | flagHasValue | flagHasMeta)
		expectLength := uint32(len(key) + len(value) + len(meta) + 8*3)

		checkMultiFormat(data, expectFlag, expectLength)

		offset := 8
		keyChecker.check(data[offset:])
		offset += 8 + len(key)
		valueChecker.check(data[offset:])
		offset += 8 + len(value)
		metaChecker.check(data[offset:])
	})

	It("key value meta header formatter FormatData", func() {
		keySource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c1",
				Type: "json",
			},
		}
		valueSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c2",
				Type: "json",
			},
		}
		metaSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c3",
				Type: "json",
			},
		}
		headerSource := &shared.JSONSourceDataFormat{
			Column: shared.Column{
				Name: "c4",
				Type: "json",
			},
		}
		format, err := NewMultiFormatContainer(keySource, valueSource, metaSource, headerSource)
		Expect(err).To(BeNil())

		key := []byte(`{"key":1}`)
		value := []byte(`{"value":2}`)
		meta := []byte(`{"meta":3}`)
		header := []byte(`{"header":4}`)

		keyChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  key,
		}
		valueChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  value,
		}
		metaChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  meta,
		}
		headerChecker := singleFormatChecker{
			magic: jsonMagic,
			data:  header,
		}

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value, meta, header, "")
		Expect(err).To(BeNil())
		defer fdata.Free()
		data := fdata.Bytes()

		expectFlag := uint16(flagHasKey | flagHasValue | flagHasMeta | flagHasHeader)
		expectLength := uint32(len(key) + len(value) + len(meta) + len(header) + 8*4)

		checkMultiFormat(data, expectFlag, expectLength)

		offset := 8
		keyChecker.check(data[offset:])
		offset += 8 + len(key)
		valueChecker.check(data[offset:])
		offset += 8 + len(value)
		metaChecker.check(data[offset:])
		offset += 8 + len(meta)
		headerChecker.check(data[offset:])
	})

	It("Custom format in both key and value", func() {
		source := &shared.CustomSourceDataFormat{
			Columns: []shared.Column{
				{
					Name: "c1",
					Type: "int",
				},
			},
			Name:    "test_in",
			Options: []string{`a="1"`, `b="2"`},
		}
		format, err := NewMultiFormatContainer(source, source, nil, nil)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal(`formatter='multi_container_in', key_columns='1',key_func_name="test_in",key_a="1",key_b="2",value_columns='1',value_func_name="test_in",value_a="1",value_b="2"`))
	})

	It("Custom format in key only", func() {
		source := &shared.CustomSourceDataFormat{
			Columns: []shared.Column{
				{
					Name: "c1",
					Type: "int",
				},
			},
			Name:    "test_in",
			Options: []string{`a="1"`, `b="2"`},
		}
		format, err := NewMultiFormatContainerFromSingleSource(source, nil)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal(`formatter='multi_container_in', key_columns='1',key_func_name="test_in",key_a="1",key_b="2"`))
	})
	It("Custom format in value only", func() {
		source := &shared.CustomSourceDataFormat{
			Columns: []shared.Column{
				{
					Name: "c1",
					Type: "int",
				},
			},
			Name:    "test_in",
			Options: []string{`a="1"`, `b="2"`},
		}
		format, err := NewMultiFormatContainerFromSingleSource(nil, source)
		Expect(err).To(Succeed())
		options := GetFormatOptions(format)
		Expect(options).To(Equal(`formatter='multi_container_in', value_columns='1',value_func_name="test_in",value_a="1",value_b="2"`))
	})
})

func checkMultiFormat(input []byte, expectFlag uint16, expectLength uint32) {
	magic := string(input[:2])
	Expect(magic).To(Equal(keyValueMagic))
	flag := binary.LittleEndian.Uint16(input[2:4])
	Expect(flag).To(Equal(expectFlag))
	length := binary.LittleEndian.Uint32(input[4:8])
	Expect(length).To(Equal(expectLength))
	total := uint32(len(input))
	Expect(length + 8).To(Equal(total))
}

type singleFormatChecker struct {
	magic string
	data  []byte
}

func (sfc *singleFormatChecker) check(input []byte) {
	Expect(len(input)).To(BeNumerically(">=", len(sfc.magic)+len(sfc.data)+4))

	magic := string(input[:2])
	Expect(magic).To(Equal(magic))
	length := binary.LittleEndian.Uint32(input[4:8])
	Expect(length).To(Equal(uint32(len(sfc.data))))
	Expect(input[8 : 8+length]).To(Equal(sfc.data))
}
