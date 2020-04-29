package format

import (
	"bytes"
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("binary formatter test", func() {
	Describe("binary formatter test", func() {
		It("binary formatter test", func() {
			format, err := NewFormat(&shared.ConfigInputOption{
				Format:   "BINARY",
				Location: kafkaconfig.DataLocationValue,
			})
			Expect(err).To(BeNil())
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("binary_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(0))
		})

		It("Test binary formatter FormatData", func() {
			value := []byte("abcde")
			format, err := NewFormat(&shared.ConfigInputOption{
				Format:   "BINARY",
				Location: kafkaconfig.DataLocationValue,
			})
			Expect(err).To(BeNil())
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, value)
			defer fdata.Free()
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			var length int32
			buf := bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})
	})
})
