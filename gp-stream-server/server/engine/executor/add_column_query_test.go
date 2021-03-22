package executor

import "fmt"

func ExampleNewAddColumnQuery() {
	tbl := NewTableExpression("test", "tbl1")
	c := NewColumnExpression("a", "text")
	q := NewAddColumnQuery(tbl, c)
	fmt.Println(q.Construct())

	// Output:
	// ALTER TABLE "test"."tbl1" ADD COLUMN a text

}
