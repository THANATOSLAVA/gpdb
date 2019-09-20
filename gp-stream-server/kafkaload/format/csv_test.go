package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
)

var _ = Describe("csv formatter test", func() {
	It("csv formatter get format test", func() {
		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format: "CSV",
		})
		Expect(format.GetFormat()).To(Equal("CSV"))
		options := format.GetFormatOption()
		Expect(len(options)).To(Equal(0))
	})

	It("Test csv formatter FormatData", func() {
		key := []byte("abcde")
		value := []byte("12345")

		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKey,
		})
		// TODO test err return
		formattedData, err := format.FormatData(key, value)
		Expect(err).To(BeNil())
		Expect(string(formattedData[0:])).To(Equal("abcde\n"))

		format = NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationValue,
		})
		// TODO test err return
		formattedData, _ = format.FormatData(key, value)
		Expect(string(formattedData[0:])).To(Equal("12345\n"))
	})

	It("Test csv formatter FormatData with invalid location", func() {
		key := []byte("abcde")
		value := []byte("12345")

		format := NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format:   "CSV",
			Location: kafkaconfig.DataLocationKeyValue,
		})

		formattedData, err := format.FormatData(key, value)
		Expect(formattedData).To(BeNil())
		Expect(err).ToNot(BeNil())
		Expect(util.ErrMessageEqual(errors.Cause(err), ErrUnknownDataLocation)).To(Equal(true))
		gplog.Debug("full error msg is:\r\n %+v", err)
	})

})
