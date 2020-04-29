package format

import (
	"bytes"
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("json formatter test", func() {
	It("json formatter get format test", func() {
		format, err := NewFormat(&shared.ConfigInputOption{
			Format: "JSON",
		})
		Expect(err).To(BeNil())
		Expect(format.GetFormat()).To(Equal("CUSTOM"))
		Expect(format.GetFormatFunction()).To(Equal("json_in"))
		Expect(len(format.GetFormatOption())).To(Equal(0))
	})

	It("Test json formatter FormatData", func() {
		format, err := NewFormat(&shared.ConfigInputOption{
			Format:   "JSON",
			Location: kafkaconfig.DataLocationKey,
		})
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
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))
	})
})
