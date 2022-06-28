package executor

import "fmt"

func ExampleNewAddColumnQuery() {
	tbl := NewTableExpression("test", "tbl1")
	c := NewColumnExpression("a", "text")
	q := NewAddColumnQuery(tbl, c)
	fmt.Println(q.Construct())

	c1 := NewColumnExpression("a", "text")
	c2 := NewColumnExpression("b", "int")
	c3 := NewColumnExpression("c", "int")
	q2 := NewAddColumnQuery(tbl, c1, c2, c3)
	fmt.Println(q2.Construct())

	// Output:
	// ALTER TABLE "test"."tbl1" ADD COLUMN a text
	// ALTER TABLE "test"."tbl1" ADD COLUMN a text, ADD COLUMN b int, ADD COLUMN c int

}
