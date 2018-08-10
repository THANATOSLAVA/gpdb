package kafkaload

import (
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
	. "github.com/greenplum-db/gpss/kafkaload/format"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"path"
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

	It("getColumnList returns '' for target list and * for ext column list if both input and mapping are empty", func() {
		cfg := Config{}
		targetColumnList, extColumnList := getColumnList(&cfg)
		Expect(targetColumnList).To(Equal(""))
		Expect(extColumnList).To(Equal("*"))
	})

	It("getColumnList returns comma separted columns if mapping is empty and input is not empty", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "b", Type: "int"},
		}
		targetColumnList, extColumnList := getColumnList(&cfg)
		Expect(targetColumnList).To(Equal("(a, b)"))
		Expect(extColumnList).To(Equal("a, b"))
	})

	It("getColumnList ignores input column returns comma separted ext columns ", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
			Column{Name: "b", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
		}
		_, extColumnList := getColumnList(&cfg)
		Expect(extColumnList).To(Equal("a, b"))
	})

	It("getColumnList returns comma separted expression if input is empty and mapping is not empty", func() {
		cfg := Config{}
		cfg.Kafka.Output.Mapping = []ColumnMap{
			ColumnMap{Name: "a", Expression: "a+1"},
			ColumnMap{Name: "b", Expression: "b*2"},
		}
		targetColumnList, extColumnList := getColumnList(&cfg)
		Expect(targetColumnList).To(Equal("(a, b)"))
		Expect(extColumnList).To(Equal("a+1, b*2"))
	})

	It("getColumnList returns comma separted expression if input and mapping are configured", func() {
		cfg := Config{}
		cfg.Kafka.Input.Columns = []Column{
			Column{Name: "a", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
			Column{Name: "b", Type: "int"},
			Column{Name: "__IGNORED__", Type: "int"},
		}
		cfg.Kafka.Output.Mapping = []ColumnMap{
			ColumnMap{Name: "a", Expression: "a+1"},
			ColumnMap{Name: "b", Expression: "b*2"},
		}
		targetColumnList, extColumnList := getColumnList(&cfg)
		Expect(targetColumnList).To(Equal("(a, b)"))
		Expect(extColumnList).To(Equal("a+1, b*2"))
	})
	Describe("extractExtTableDesc tests", func() {
		It("CSV format external table", func() {
			configFilePath := path.Join("config", "job_test_csv.yml")
			config := ParseConfig(configFilePath)
			format := NewFormat(config)
			extTableDesc := extractExtTableDesc(config, "", format)
			Expect(extTableDesc.Format).To(Equal("CSV"))
			Expect(extTableDesc.Option).To(Equal(""))
		})
		It("Delimited format external table", func() {
			configFilePath := path.Join("config", "config_test_delimited_upper.yml")
			config := ParseConfig(configFilePath)
			format := NewFormat(config)
			extTableDesc := extractExtTableDesc(config, "", format)
			Expect(extTableDesc.Format).To(Equal("CUSTOM"))
			Expect(extTableDesc.Option).To(Equal("formatter='delimited_in',delimiter='ttt'"))
		})
	})
})
