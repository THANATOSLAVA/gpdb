package executor

import "fmt"

func ExampleNewInsertQuery() {
	into := NewTableExpression("test", "into")
	from := NewTableExpression("test", "from")
	col := ToNames([]string{"a", "b"})
	s := NewSelectQueryFromTable(col, from, nil)
	q := NewInsertQuery(into, col, s)
	fmt.Println(q.Construct())
	// Output: INSERT INTO "test"."into"("a","b") SELECT "a","b" FROM "test"."from"
}
