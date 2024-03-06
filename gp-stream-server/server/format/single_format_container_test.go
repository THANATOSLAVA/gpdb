package format

import (
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var _ = Describe("single format formatter test", func() {
	It("SingleFormatContainer with invalid location", func() {
		format, err := NewSingleFormatContainer(&shared.CSVSourceDataFormat{},
			kafkaconfig.DataLocationKeyValue)
		Expect(format).To(BeNil())
		Expect(err).To(Equal(errUnknownDataLocation))
	})

	It("SingleFormatContainer selects key", func() {
		key := []byte("abcde")
		value := []byte("12345")
		format, err := NewSingleFormatContainer(&shared.CSVSourceDataFormat{},
			kafkaconfig.DataLocationKey)
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value, nil, nil, "")
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))
	})

	It("SingleFormatContainer selects value", func() {
		key := []byte("abcde")
		value := []byte("12345")
		format, err := NewSingleFormatContainer(&shared.CSVSourceDataFormat{},
			kafkaconfig.DataLocationValue)
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value, nil, nil, "")
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("12345\n"))
	})
})
