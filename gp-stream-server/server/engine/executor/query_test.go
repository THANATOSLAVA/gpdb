package executor

import (
	"fmt"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
)

func ExampleSimpleExpression() {
	e := SimpleExpression("a = 1")
	fmt.Println(e)
	// Output: a = 1
}

func ExampleNameExpression() {
	n := NameExpression("a")
	fmt.Println(n)
	// Output: "a"
}

func ExamplePrefixNameExpression() {
	n := NameExpression("a")
	p := NewPrefixNameExpression(n, "ext")
	fmt.Println(p)
	// Output: ext."a"
}

func ExampleAliasExpression() {
	e := SimpleExpression("b + 1")
	a := NewAliasExpression(e, "condition")
	fmt.Println(a)
	// Output: b + 1 AS condition
}

func ExampleEqualExpression() {
	left := NameExpression("a")
	right := SimpleExpression("b + 1")
	e := NewEqualExpression(left, right)
	fmt.Println(e)
	// Output: "a" = b + 1
}

func ExampleToNames() {
	c := []string{"a", "b", "c"}
	names := ToNames(c)
	for _, n := range names {
		fmt.Println(n)
	}
	// Output:
	// "a"
	// "b"
	// "c"
}

func ExampleToSimpleExprs() {
	c := []string{"a + 1", "b * 2", "c::int"}
	exprs := ToSimpleExprs(c)
	for _, e := range exprs {
		fmt.Println(e)
	}
	// Output:
	// a + 1
	// b * 2
	// c::int
}

func ExampleJoinExpressions() {
	c := []string{"a", "b", "c"}
	names := ToNames(c)
	str := JoinExpressions(names, ",")
	fmt.Println(str)
	// Output: "a","b","c"
}

func ExampleTableExpression() {
	t := NewTableExpression("", "tbl")
	fmt.Println(t)
	t = NewTableExpression("test", "tbl")
	fmt.Println(t)
	t = t.withAlias("ext")
	fmt.Println(t)
	// Output:
	// "tbl"
	// "test"."tbl"
	// "test"."tbl" AS ext
}

var _ = table.DescribeTable("InvokeUserDefinedFunctionExpression test",
	func(sourceTableAlias, schema, function string, properties map[string]string, expected string) {
		e := NewInvokeUserDefinedFunctionExpression(sourceTableAlias, schema, function, properties)
		Expect(e.String()).To(Equal(expected))
	},
	table.Entry("empty schema and empty properties", "s", "", "add", nil, `add(s,'{}'::json)`),
	table.Entry("empty schema and none empty properties", "s", "", "add", map[string]string{"a": "b"}, `add(s,'{"a":"b"}'::json)`),
	table.Entry("schema and properties", "s", "public", "add", map[string]string{"a": "b"}, `public.add(s,'{"a":"b"}'::json)`),
	table.Entry("schema and properties", "$1", "public", "add", map[string]string{"a": "b"}, `public.add($1,'{"a":"b"}'::json)`),
)
