package format

import (
	"bytes"
	"encoding/binary"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("json formatter test", func() {

	var format Format
	BeforeEach(func() {
		gplog.InitializeLogging("gpkafkaload", "")
		cfg := &Config{}
		cfg.Kafka.Input.Format = "JSON"
		format = NewFormat(cfg)
	})

	It("json formatter get format test", func() {
		Expect(format.GetFormatter()).To(Equal("CUSTOM"))
	})

	It("json formatter get option test", func() {
		Expect(format.GetOption()).To(Equal("formatter='json_in'"))
	})

	It("Test json formatter FormatData", func() {
		data := []byte("12345")
		formattedData := format.FormatData(data)
		Expect(len(formattedData)).To(Equal(13))
		Expect(string(formattedData[:4])).To(Equal("NOSJ"))
		var length int32
		buf := bytes.NewBuffer(formattedData[4:8])
		binary.Read(buf, binary.LittleEndian, &length)
		Expect(length).To(Equal(int32(5)))
		Expect(string(formattedData[8:])).To(Equal("12345"))
	})

})
