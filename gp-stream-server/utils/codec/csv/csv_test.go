package csv_test

import (
	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/codec/csv"
	"io"
	"strings"
	"testing"
)

func TestReader(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Reader Suite")
}

var _ = Describe("csv test", func() {
	table.DescribeTable("reader test", func(source string, expected [][]csv.Element) {
		r := csv.NewReader(strings.NewReader(source))
		i := 0
		for {
			record, err := r.Read()
			if err == io.EOF {
				break
			}
			Expect(err).NotTo(HaveOccurred())
			for j, col := range record {
				Expect(col).To(Equal(expected[i][j]))
			}
			i++
		}
	},
		table.Entry("single line all quoted", `"a","b"`,
			[][]csv.Element{{{Null: false, Value: "a"}, {Null: false, Value: "b"}}}),
		table.Entry("single line with no quote column", `"a",,"b"`,
			[][]csv.Element{{{Null: false, Value: "a"}, {Null: true, Value: ""}, {Null: false, Value: "b"}}}),
		table.Entry("no quote -> null, empty quote -> empty string", `"a",,"b"
"c","d",""`,
			[][]csv.Element{
				{{Null: false, Value: "a"}, {Null: true, Value: ""}, {Null: false, Value: "b"}},
				{{Null: false, Value: "c"}, {Null: false, Value: "d"}, {Null: false, Value: ""}},
			},
		),
		table.Entry("special character", "\"a\na\",\"b\r\nb\",\"c\"\"c\",\"d,d\",\"e'e\"",
			[][]csv.Element{
				{{Null: false, Value: "a\na"}, {Null: false, Value: "b\r\nb"}, {Null: false, Value: "c\"c"}, {Null: false, Value: "d,d"}, {Null: false, Value: "e'e"}},
			}),
	)
})
