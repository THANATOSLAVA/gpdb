package executor

import "fmt"

func ExampleNewTruncateQuery() {
	tbl := NewTableExpression("test", "tbl")
	q := NewTruncateQuery(tbl)
	fmt.Println(q.Construct())
	// Output: TRUNCATE TABLE "test"."tbl"
}
