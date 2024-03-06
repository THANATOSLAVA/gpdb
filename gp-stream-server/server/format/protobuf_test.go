package format

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"

	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("protobuf formatter test", func() {
	Describe("protobuf formatter test", func() {
		It("protobuf formatter test", func() {
			format, err := NewFormat(&shared.ProtobufSourceDataFormat{})
			Expect(err).To(BeNil())
			Expect(format.GetFormat()).To(Equal("CUSTOM"))
			Expect(format.GetFormatFunction()).To(Equal("protobuf_in"))
			formatOptions := format.GetFormatOption()
			Expect(len(formatOptions)).To(Equal(0))
		})
	})
})
