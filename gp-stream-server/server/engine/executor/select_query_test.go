package executor

import (
	"fmt"
)

func ExampleNewSelectQueryFromTable() {
	tbl := NewTableExpression("test", "tbl")
	col := []Expression{NameExpression("a"), SimpleExpression("b + 1")}
	q := NewSelectQueryFromTable(nil, tbl, nil)
	fmt.Println(q.construct())

	q = NewSelectQueryFromTable(col, tbl, nil)
	fmt.Println(q.construct())

	cond1 := []Expression{SimpleExpression("c=1")}
	q = NewSelectQueryFromTable(col, tbl, cond1)
	fmt.Println(q.construct())

	cond2 := []Expression{SimpleExpression("c=1"), SimpleExpression("d < 2")}
	q = NewSelectQueryFromTable(col, tbl, cond2)
	fmt.Println(q.construct())
	// Output:
	// SELECT * FROM "test"."tbl"
	// SELECT "a",b + 1 FROM "test"."tbl"
	// SELECT "a",b + 1 FROM "test"."tbl" WHERE c=1
	// SELECT "a",b + 1 FROM "test"."tbl" WHERE c=1 AND d < 2
}

func ExampleNewSelectQueryFromSubquery() {
	tbl := NewTableExpression("test", "tbl")
	c1 := NameExpression("a")
	c2 := NewAliasExpression(SimpleExpression("b + 1"), "b")
	columns := []Expression{c1, c2}
	sub := NewSelectQueryFromTable(columns, tbl, nil)

	cond := SimpleExpression("ext.b > 1")
	c := AddAlias(ToNames([]string{"a", "b"}), "ext")
	q := NewSelectQueryFromSubquery(c, sub.withAlias("ext"), []Expression{cond})
	fmt.Println(q.construct())

	// Output:
	// SELECT ext."a",ext."b" FROM (SELECT "a",b + 1 AS b FROM "test"."tbl") AS ext WHERE ext.b > 1
}

func ExampleNewSelectJoinQueryFromTable() {
	tbl1 := NewTableExpression("test", "tbl1")
	tbl2 := NewTableExpression("test", "tbl2")
	//columns1 := []string{"a", "b", "c"}
	columns2 := []string{"c1", "c2", "c3"}
	left := SimpleExpression("tbl1.a")
	right := SimpleExpression("tbl2.c1")
	on := []Expression{NewEqualExpression(left, right)}
	join := newJoinSubExpression("LEFT OUTER", tbl1, on)
	cond := []Expression{SimpleExpression("tbl2.c2 > 0")}
	q := NewSelectJoinQueryFromTable(ToNames(columns2), tbl2, join, cond)

	fmt.Println(q.construct())
	// Output:
	// SELECT "c1","c2","c3" FROM "test"."tbl2" LEFT OUTER JOIN "test"."tbl1" ON tbl1.a = tbl2.c1 WHERE tbl2.c2 > 0
}
