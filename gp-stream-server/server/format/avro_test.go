package format

import (
	"bytes"
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("avro formatter test", func() {
	Describe("avro formatter for avro file test", func() {
		It("avro formatter test", func() {
			format, err := NewFormat(&shared.ConfigInputOption{
				Format: "AVRO",
			})
			Expect(err).To(BeNil())
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("avro_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(0))
		})

		It("Test avro formatter FormatData", func() {
			key := []byte("12345")
			format, err := NewFormat(&shared.ConfigInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationKey,
			})
			Expect(err).To(BeNil())
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, key)
			defer fdata.Free()
			Expect(err).To(BeNil())
			formattedData := fdata.Bytes()
			Expect(len(formattedData)).To(Equal(13))
			Expect(string(formattedData[:2])).To(Equal(avroMagic))
			var length int32
			buf := bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("12345"))
		})

	})
})
