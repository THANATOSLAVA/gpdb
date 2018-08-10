package format

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("csv formatter test", func() {

	var format Format
	BeforeEach(func() {
		gplog.InitializeLogging("gpkafkaload", "")
		cfg := &Config{}
		cfg.Kafka.Input.Format = "TEXT"
		format = NewFormat(cfg)
	})

	It("csv formatter get format test", func() {
		Expect(format.GetFormatter()).To(Equal("TEXT"))
	})

	It("csv formatter get option test", func() {
		Expect(format.GetOption()).To(Equal(""))
	})

	It("Test csv formatter FormatData", func() {
		data := []byte("12345 xxx")
		formattedData := format.FormatData(data)
		Expect(string(formattedData[0:])).To(Equal("12345 xxx\n"))
	})

})
