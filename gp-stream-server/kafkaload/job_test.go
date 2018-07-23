package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("job helper functions test", func() {
	BeforeEach(func() {
		gplog.InitializeLogging("gpkafkaload", "")
	})

	It("getTableElementList returns column clause for create external table", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "b", Type: "int"},
		}
		Expect(getTableElementList(&cfg)).To(Equal("a int, b int"))
	})

	It("getTableElementList returns column clause with ignored for create external table", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
			Column{Name: "b", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
		}
		Expect(getTableElementList(&cfg)).To(Equal("a int, __IGNORED__1 int, b int, __IGNORED__2 int"))
	})

	It("getColumnList returns * if columns is empty", func() {
		cfg := Config{}
		Expect(getColumnList(&cfg)).To(Equal("*"))
	})

	It("getColumnList returns comma separted columns", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "b", Type: "int"},
		}
		Expect(getColumnList(&cfg)).To(Equal("a, b"))
	})

	It("getColumnList ignores column returns comma separted columns ", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
			Column{Name: "b", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
		}
		Expect(getColumnList(&cfg)).To(Equal("a, b"))
	})
})
