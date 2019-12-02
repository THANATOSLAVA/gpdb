package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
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
		value := []byte("12345")

		format, err := NewFormat(&shared.ConfigInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKey,
		})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		fdata, err := format.FormatData(fpool, key, value)
		defer fdata.Free()
		Expect(err).To(BeNil())
		formattedData := fdata.Bytes()
		Expect(string(formattedData)).To(Equal("abcde\n"))

		format, err = NewFormat(&shared.ConfigInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationValue,
		})
		Expect(err).To(BeNil())
		fdata2, err := format.FormatData(fpool, key, value)
		defer fdata2.Free()
		Expect(err).To(BeNil())
		formattedData = fdata2.Bytes()
		Expect(string(formattedData)).To(Equal("12345\n"))
	})

	It("Test csv formatter FormatData with invalid location", func() {
		key := []byte("abcde")
		value := []byte("12345")

		format, err := NewFormat(&shared.ConfigInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKeyValue,
		})
		Expect(err).To(BeNil())

		fpool := NewFPool()
		_, err = format.FormatData(fpool, key, value)
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))
		gplog.Debug("full error msg is:\r\n %+v", err)
	})

})
