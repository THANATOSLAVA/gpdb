package format

import (
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/testhelper"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("format test", func() {
	It("unsupported format", func() {
		defer testhelper.ShouldPanicWithMessage("aaa formatter is not supported!")
		NewFormat(&kafkaconfig.ConfigKafkaInputOption{
			Format: "aaa",
		})
	})
	It("GetFormatOption csv test", func() {
		option := kafkaconfig.ConfigKafkaInputOption{
			Format: "CSV",
		}
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal(""))
	})

	It("GetFormatOption delimited test", func() {
		option := kafkaconfig.ConfigKafkaInputOption{
			Format: "DELIMITED",
		}

		option.DelimitedOption.Delimiter = "|"
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='delimited_in', delimiter='|'"))
	})

	It("GetFormatOption json test", func() {
		option := kafkaconfig.ConfigKafkaInputOption{
			Format: "JSON",
		}

		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='json_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := kafkaconfig.ConfigKafkaInputOption{
			Format: "AVRO",
		}

		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='avro_in'"))
	})

	It("GetFormatOption avro test", func() {
		option := kafkaconfig.ConfigKafkaInputOption{
			Format: "AVRO",
		}
		option.AvroOption.SchemaURL = "http://localhost:8081"
		options := GetFormatOption(NewFormat(&option))
		Expect(options).To(Equal("formatter='confluent_avro_in', schema_url_0='http://localhost:8081'"))
	})
})
