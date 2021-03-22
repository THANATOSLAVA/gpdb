package executor

import "fmt"

func ExampleNewDeleteQuery() {
	tbl1 := NewTableExpression("test", "tbl1")
	tbl2 := NewTableExpression("test", "tbl2")
	sub := NewSelectQueryFromTable(nil, tbl2, nil)
	left := NewPrefixNameExpression(NameExpression("a"), "tbl1")
	right := NewPrefixNameExpression(NameExpression("a"), "tbl2")
	eq := NewEqualExpression(left, right)
	cond := []Expression{eq}
	target := NewAliasExpression(tbl1, "tbl1")
	using := sub.withAlias("tbl2")
	q := NewDeleteUsingQuery(target, using, cond)
	fmt.Println(q.Construct())
	q = NewDeleteQuery(tbl1, []Expression{SimpleExpression("a = 1")})
	fmt.Println(q.Construct())

	// Output:
	// DELETE FROM "test"."tbl1" AS tbl1 USING (SELECT * FROM "test"."tbl2") AS tbl2 WHERE tbl1."a" = tbl2."a"
	// DELETE FROM "test"."tbl1" WHERE a = 1
}
