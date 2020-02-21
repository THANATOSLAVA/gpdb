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

var _ = Describe("delimited formatter test", func() {
	It("delimited formatter get format test", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "DELIMITED"
		option.DelimitedOption.Delimiter = "abc"
		format, err := NewFormat(option)
		Expect(err).To(BeNil())

		Expect(format.GetFormat()).To(Equal("CUSTOM"))
		Expect(format.GetFormatFunction()).To(Equal("delimited_in"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(1))
		Expect(options[0]).To(Equal("delimiter='abc'"))
	})

	It("Test delimited formatter FormatData", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "DELIMITED"
		option.DelimitedOption.Delimiter = "abc"

		key := []byte("12345")
		value := []byte("abcde")

		option.Location = kafkaconfig.DataLocationKey
		format, err := NewFormat(option)
		Expect(err).To(BeNil())
		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value)
		Expect(err).To(BeNil())
		defer fdata.Free()
		formattedData := fdata.Bytes()
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:2])).To(Equal(DelimitedMagic))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))

		option.Location = kafkaconfig.DataLocationValue
		format, err = NewFormat(option)
		Expect(err).To(BeNil())

		fdata2, err := format.FormatData(fpool, key, value)
		Expect(err).To(BeNil())
		defer fdata2.Free()
		formattedData = fdata2.Bytes()
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:2])).To(Equal(DelimitedMagic))
		buf = bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("abcde"))
	})

	It("Test delimited formatter FormatData with invalid location", func() {
		option := &shared.ConfigInputOption{}
		option.Format = "DELIMITED"
		option.DelimitedOption.Delimiter = "abc"

		key := []byte("12345")
		value := []byte("abcde")

		option.Location = kafkaconfig.DataLocationKeyValue
		format, err := NewFormat(option)
		Expect(err).To(BeNil())
		fpool := NewFPool()
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))
		gplog.Debug("full error msg is %+v", err)

	})

})
