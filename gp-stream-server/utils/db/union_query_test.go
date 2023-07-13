package db

import "fmt"

func ExampleNewUnionQuery() {
	q := NewUnionQuery()
	q.Append("SELECT a1, b1 FROM t1")
	q.AppendQuery(NewSelectQueryFromTable([]Expression{SimpleExpression("a2"), SimpleExpression("b2")},
		NewTableExpression("s2", "t2"), []Expression{SimpleExpression("a2>1")}))
	fmt.Println(q.Construct())
	// Output: (SELECT a1, b1 FROM t1) UNION ALL (SELECT a2,b2 FROM "s2"."t2" WHERE a2>1)
}
