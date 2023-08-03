package db

import "fmt"

func ExampleNewUpsertQuery() {
	into := NewTableExpression("test", "into")
	from := NewTableExpression("test", "from")
	col := ToNames([]string{"a", "b", "c"})
	set := []string{"b", "c"}
	constraint := []string{"a"}
	s := NewSelectQueryFromTable(col, from, nil)
	q := NewUpsertQuery(into, col, s, set, constraint)
	fmt.Println(q.Construct())

	into = NewTableExpression("test", "into")
	from = NewTableExpression("test", "from")
	col = ToNames([]string{"a", "b", "c"})
	set = []string{"c"}
	constraint = []string{"a", "b"}
	s = NewSelectQueryFromTable(col, from, nil)
	q = NewUpsertQuery(into, col, s, set, constraint)
	fmt.Println(q.Construct())

	// Output: INSERT INTO "test"."into"("a","b","c") SELECT "a","b","c" FROM "test"."from" ON CONFLICT (a) DO UPDATE SET "b" = EXCLUDED.b,"c" = EXCLUDED.c
	// INSERT INTO "test"."into"("a","b","c") SELECT "a","b","c" FROM "test"."from" ON CONFLICT (a, b) DO UPDATE SET "c" = EXCLUDED.c

}
