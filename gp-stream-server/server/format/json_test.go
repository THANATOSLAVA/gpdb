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
		value := []byte("abcde")
		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value)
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

		format, err = NewFormat(&shared.ConfigInputOption{
			Format:   "JSON",
			Location: kafkaconfig.DataLocationValue,
		})
		Expect(err).To(BeNil())
		fdata2, err := format.FormatData(fpool, key, value)
		Expect(err).To(BeNil())
		defer fdata2.Free()
		formattedData = fdata2.Bytes()
		buf = bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("abcde"))
	})

	It("Test json formatter FormatData with invalid location", func() {
		format, err := NewFormat(&shared.ConfigInputOption{
			Format:   "JSON",
			Location: kafkaconfig.DataLocationKeyValue,
		})
		Expect(err).To(BeNil())

		key := []byte("12345")
		value := []byte("abcde")
		fpool := NewFPool()
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))
		gplog.Debug("full error msg is %+v", err)

	})

})
