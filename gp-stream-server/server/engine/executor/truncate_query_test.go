package executor

import "fmt"

func ExampleNewTruncateQuery() {
	tbl := NewTableExpression("test", "tbl")
	q := NewTruncateQuery(tbl)
	fmt.Println(q.construct())
	// Output: TRUNCATE TABLE "test"."tbl"
}
