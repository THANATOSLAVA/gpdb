package format

import (
	"bytes"
	"encoding/binary"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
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
			value := []byte("abcde")
			format, err := NewFormat(&shared.ConfigInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationKey,
			})
			Expect(err).To(BeNil())
			fpool := NewFPool()
			fdata, err := format.FormatData(fpool, key, value)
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

			format, err = NewFormat(&shared.ConfigInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationValue,
			})
			Expect(err).To(BeNil())

			fdata2, err := format.FormatData(fpool, key, value)
			defer fdata2.Free()
			Expect(err).To(BeNil())
			formattedData = fdata2.Bytes()
			buf = bytes.NewBuffer(formattedData[4:8])
			binary.Read(buf, binary.LittleEndian, &length)
			Expect(length).To(Equal(int32(5)))
			Expect(string(formattedData[8:])).To(Equal("abcde"))
		})

		It("Test avro formatter FormatData with invalid location", func() {
			key := []byte("12345")
			value := []byte("abcde")
			format, err := NewFormat(&shared.ConfigInputOption{
				Format:   "AVRO",
				Location: kafkaconfig.DataLocationKeyValue,
			})
			Expect(err).To(BeNil())

			fpool := NewFPool()
			_, err = format.FormatData(fpool, key, value)
			Expect(err).ToNot(BeNil())
			Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))

			//avro case log err in 3 different ways. At most time, the 1st way(whole msg) is enough
			gplog.Debug("whole err is:\r\n %+v\r\n", err)
			type stackTracer interface {
				StackTrace() errors.StackTrace
			}
			wrapErr, ok := err.(stackTracer)
			Expect(ok).To(Equal(true))
			rawErr, ok := errors.Cause(err).(stackTracer)
			Expect(ok).To(Equal(true))
			gplog.Debug("raw err stack is:\r\n %+v\r\n", rawErr.StackTrace())
			gplog.Debug("wrap err stack is:\r\n %+v", wrapErr.StackTrace())
		})
	})
})
