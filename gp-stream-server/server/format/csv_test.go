package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format, err := NewFormat(&shared.ConfigInputOption{
			Format: "CSV",
		})
		Expect(err).To(BeNil())
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(0))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		format, err := NewFormat(&shared.ConfigInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKey,
		})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))
	})
})
