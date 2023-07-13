package format

import (
	"bytes"
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("json formatter test", func() {
	It("json formatter get format test", func() {
		format, err := NewFormat(&shared.JSONSourceDataFormat{})
		Expect(err).To(BeNil())
		Expect(format.GetFormat()).To(Equal("CUSTOM"))
		Expect(format.GetFormatFunction()).To(Equal("json_in"))
		Expect(len(format.GetFormatOption())).To(Equal(0))
	})

	It("Test json formatter FormatData", func() {
		format, err := NewFormat(&shared.JSONSourceDataFormat{})
		Expect(err).To(BeNil())
		key := []byte("12345")
		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		Expect(err).To(BeNil())
		defer fdata.Free()
		formattedData := fdata.Bytes()
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:2])).To(Equal(jsonMagic))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		err = binary.Read(buf, binary.LittleEndian, &length)
		Expect(err).To(BeNil())
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))
	})

	It("Test jsonl formatter FormatData", func() {
		format, err := NewFormat(&shared.JSONSourceDataFormat{IsJsonl: true, NewLine: "\r\n"})
		Expect(err).To(BeNil())
		key := []byte("12\r\n34\r\n56")
		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		Expect(err).To(BeNil())
		defer fdata.Free()
		formattedData := fdata.Bytes()
		Expect(len(formattedData)).To(Equal(30))
		Expect(string(formattedData[:2])).To(Equal(jsonMagic))
		Expect(string(formattedData[10:12])).To(Equal(jsonMagic))
		Expect(string(formattedData[20:22])).To(Equal(jsonMagic))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		err = binary.Read(buf, binary.LittleEndian, &length)
		Expect(err).To(BeNil())
		Expect(length).To(Equal(int32(2)))
		Expect(string(formattedData[28:])).To(Equal("56"))
	})
})
