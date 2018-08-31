package format

import (
	"github.com/greenplum-db/gp-common-go-libs/testhelper"
	"github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("format test", func() {
	It("unsupported format", func() {
		defer testhelper.ShouldPanicWithMessage("aaa formatter is not supported!")
		NewFormat(&common.FormatOption{
			Format: "aaa",
		})
	})
	It("GetFormatOption csv test", func() {
		option := common.FormatOption{
			Format: "CSV",
		}
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal(""))
	})

	It("GetFormatOption delimited test", func() {
		option := common.FormatOption{
			Format: "DELIMITED",
		}

		option.DelimitedOption.Delimiter = "|"
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='delimited_in', delimiter='|'"))
	})

	It("GetFormatOption json test", func() {
		option := common.FormatOption{
			Format: "JSON",
		}

		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='json_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := common.FormatOption{
			Format: "AVRO",
		}

		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='avro_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := common.FormatOption{
			Format: "CONFLUENTAVRO",
		}
		option.AvroOption.SchemaURL = "http://localhost:8081"
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='confluent_avro_in', schema_url_0='http://localhost:8081'"))
	})
})
