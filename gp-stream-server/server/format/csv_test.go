package format

import (
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format, err := NewFormat(&shared.CSVFormat{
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
		Expect(strings.Join(options, " ")).To(Equal(`header quote as '''' delimiter as ',' null as 'NA' force not null  col1,col2,col3 escape as '|' newline  'CR' fill missing fields`))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		format, err := NewFormat(&shared.CSVFormat{})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))
	})
})
