package format

import (
	"strings"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format, err := NewFormat(&shared.CSVSourceDataFormat{
			Columns:           nil,
			Delimiter:         ",",
			Quote:             "'",
			Null:              "NA",
			Escape:            "|",
			ForceNotNull:      "col1,col2,col3",
			NewLine:           "CR",
			FillMissingFields: true,
			Header:            true,
		})
		Expect(err).To(BeNil())
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(strings.Join(options, " ")).To(Equal(`header quote as '''' delimiter as E'\x2c' null as 'NA' force not null  col1,col2,col3 escape as E'\x7c' newline 'CR' fill missing fields`))

	})

	It("csv formatter get format test with some option start with escape", func() {
		format, err := NewFormat(&shared.CSVSourceDataFormat{
			Columns:           nil,
			Delimiter:         "\t",
			Quote:             "\x12",
			Null:              "NA",
			Escape:            "\x14",
			ForceNotNull:      "col1,col2,col3",
			NewLine:           "CR",
			FillMissingFields: true,
			Header:            true,
		})
		Expect(err).To(BeNil())
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(strings.Join(options, " ")).To(Equal(`header quote as E'\x12' delimiter as E'\x9' null as 'NA' force not null  col1,col2,col3 escape as E'\x14' newline 'CR' fill missing fields`))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		format, err := NewFormat(&shared.CSVSourceDataFormat{})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))
	})

	It("Test csv formatter FormatData with newline in the end of file", func() {
		key := []byte("abcde\n")
		format, err := NewFormat(&shared.CSVSourceDataFormat{})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))
	})

	It("Test csv formatter FormatData with NewLine is set", func() {
		key := []byte("abcde")
		format, err := NewFormat(&shared.CSVSourceDataFormat{
			NewLine: "\r",
		})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\r"))
	})

	It("Test print newline normally in different config", func() {
		in := "LF"
		out := TransToPrintableNewline(in)
		Expect(out).To(Equal("\n"))
		in = "CR"
		out = TransToPrintableNewline(in)
		Expect(out).To(Equal("\r"))
		in = "CRLF"
		out = TransToPrintableNewline(in)
		Expect(out).To(Equal("\r\n"))
		in = ""
		out = TransToPrintableNewline(in)
		Expect(out).To(Equal("\n"))
		//illegal, only for test
		in = "abc"
		out = TransToPrintableNewline(in)
		Expect(out).To(Equal(in))
	})

})
