package executor

import "fmt"

func ExampleNewUpdateQuery() {
	into := NewTableExpression("test", "tbl1")
	from := NewTableExpression("test", "tbl2")
	set := []string{"s1", "s2"}
	match := []string{"m1", "m2"}

	q := NewUpdateQuery(into, from, set, match, "c > 0")
	fmt.Println(q.Construct())

	// Output: UPDATE "test"."tbl1" AS into_table SET "s1" = ext.s1,"s2" = ext.s2 FROM "test"."tbl2" AS ext WHERE into_table."m1" = ext.m1 AND into_table."m2" = ext.m2 AND (c > 0)
}

func ExampleNewSimpleUpdateQuery() {
	tbl := NewTableExpression("test", "tbl")
	set := []Expression{
		SimpleExpression("a"),
		SimpleExpression("b"),
	}
	exprs := []Expression{
		SimpleExpression("a+1"),
		SimpleExpression("b*2"),
	}
	q := NewSimpleUpdateQuery(tbl, set, exprs)
	fmt.Println(q.Construct())

	// Output: UPDATE "test"."tbl" SET a = a+1, b = b*2
}
